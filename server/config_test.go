package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadConfig_Defaults(t *testing.T) {
	cfg, err := loadConfig(map[string]any{})
	require.NoError(t, err)
	require.Empty(t, cfg.BotToken)
	require.Empty(t, cfg.AllowedUserIDs)
	require.True(t, cfg.AlertInteractions)
	require.True(t, cfg.AlertCompleted)
	require.True(t, cfg.AlertFailed)
	require.False(t, cfg.AlertReview)
	require.False(t, cfg.AlertColumnMoves)
	require.False(t, cfg.FeedbackWake)
	require.ElementsMatch(t, []string{"bot_token"}, cfg.missingSettings())
}

func TestLoadConfig_AllFields(t *testing.T) {
	cfg, err := loadConfig(map[string]any{
		"bot_token":          " 123:abc ",
		"allowed_user_ids":   " 42, 7 ,,1001 ",
		"kandev_url":         "https://kandev.tail.ts.net:38429/",
		"alert_interactions": false,
		"alert_completed":    false,
		"alert_failed":       false,
		"alert_review":       true,
		"alert_column_moves": true,
		"feedback_wake":      true,
	})
	require.NoError(t, err)
	require.Equal(t, "123:abc", cfg.BotToken)
	require.Equal(t, []int64{42, 7, 1001}, cfg.AllowedUserIDs)
	require.Equal(t, "https://kandev.tail.ts.net:38429", cfg.KandevURL)
	require.False(t, cfg.AlertInteractions)
	require.False(t, cfg.AlertCompleted)
	require.False(t, cfg.AlertFailed)
	require.True(t, cfg.AlertReview)
	require.True(t, cfg.AlertColumnMoves)
	require.True(t, cfg.FeedbackWake)
	require.Empty(t, cfg.missingSettings())
}

func TestLoadConfig_IgnoresLegacyTriageSettings(t *testing.T) {
	baseline, err := loadConfig(map[string]any{"kandev_url": "https://kandev.example"})
	require.NoError(t, err)
	migrated, err := loadConfig(map[string]any{
		"kandev_url": "https://kandev.example", "triage_agent_profile": "obsolete", "start_agent": true,
	})
	require.NoError(t, err)
	require.Equal(t, baseline, migrated)
}

func TestLoadConfig_DeduplicatesUserIDs(t *testing.T) {
	cfg, err := loadConfig(map[string]any{"allowed_user_ids": "42,42, 7"})
	require.NoError(t, err)
	require.Equal(t, []int64{42, 7}, cfg.AllowedUserIDs)
}

func TestLoadConfig_RejectsInvalidUserID(t *testing.T) {
	for _, raw := range []string{"42,abc", "-5", "0", "12.5", "@someone"} {
		_, err := loadConfig(map[string]any{"allowed_user_ids": raw})
		require.Error(t, err, raw)
		require.Contains(t, err.Error(), "allowed_user_ids")
	}
}

func TestLoadConfig_UserIDErrorsNameThePositionNotTheValue(t *testing.T) {
	// A fake bot token, assembled at run time so secret scanners do not flag the
	// source as a real credential.
	botID, secret := "123456789", "AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw"
	_, err := loadConfig(map[string]any{"allowed_user_ids": "42, " + botID + ":" + secret})
	require.Error(t, err)
	require.Equal(t, "allowed_user_ids: l’entrée 2 doit être un identifiant Telegram numérique", err.Error())
	for _, part := range []string{botID, secret, secret[:5]} {
		require.NotContains(t, err.Error(), part)
	}
}

func TestLoadConfig_RejectsInvalidKandevURL(t *testing.T) {
	for _, raw := range []string{"kandev.local", "ftp://kandev.local", "http://", "://x"} {
		_, err := loadConfig(map[string]any{"kandev_url": raw})
		require.Error(t, err, raw)
		require.Contains(t, err.Error(), "kandev_url")
	}
}

func TestLoadConfig_RejectsKandevURLWithCredentialsQueryOrFragment(t *testing.T) {
	for _, raw := range []string{
		"https://user:s3cret@kandev.example",
		"https://user@kandev.example",
		"https://kandev.example/?tab=1",
		"https://kandev.example/#inbox",
	} {
		_, err := loadConfig(map[string]any{"kandev_url": raw})
		require.Error(t, err, raw)
		require.Contains(t, err.Error(), "kandev_url")
		require.NotContains(t, err.Error(), "s3cret", "the error never echoes credentials")
	}
}

func TestLoadConfig_KandevURLErrorsNeverEchoTheValue(t *testing.T) {
	cases := map[string]string{
		"ftp://alice:hunter2@kandev.example":          "http ou https",
		"https://alice:hunter2@kandev.example":        "nom d’utilisateur et le mot de passe",
		"https://kandev.example/?alice=hunter2":       "paramètres de requête",
		"https://kandev.example/#alice-hunter2":       "fragment",
		"https://alice:hunter2@kandev.example/?x=1#y": "nom d’utilisateur et le mot de passe",
	}
	for raw, want := range cases {
		_, err := loadConfig(map[string]any{"kandev_url": raw})
		require.Error(t, err, raw)
		require.Contains(t, err.Error(), want, raw)
		require.NotContains(t, err.Error(), "alice", raw)
		require.NotContains(t, err.Error(), "hunter2", raw)
	}
}

func TestConfig_WarnsOnLoopbackKandevURL(t *testing.T) {
	for _, raw := range []string{"http://localhost:3000", "http://127.0.0.1:3000/", "http://[::1]:3000", "http://LocalHost"} {
		cfg, err := loadConfig(map[string]any{"kandev_url": raw})
		require.NoError(t, err, raw)
		warnings := cfg.warnings()
		require.Len(t, warnings, 1, raw)
		require.Contains(t, warnings[0], "kandev_url")
	}
	for _, raw := range []string{"", "https://kandev.tail.ts.net", "http://192.168.1.20:3000"} {
		cfg, err := loadConfig(map[string]any{"kandev_url": raw})
		require.NoError(t, err, raw)
		require.Empty(t, cfg.warnings(), raw)
	}
}

func TestConfig_IsAllowed(t *testing.T) {
	cfg := config{AllowedUserIDs: []int64{42}}
	require.True(t, cfg.isAllowed(42))
	require.False(t, cfg.isAllowed(43))
	require.False(t, config{}.isAllowed(42), "an empty allowlist answers nobody")
}

func TestLoadConfig_HumanSteps(t *testing.T) {
	cfg, err := loadConfig(nil)
	require.NoError(t, err)
	require.True(t, cfg.AlertHumanSteps)
	require.True(t, cfg.AlertInteractions)
	require.False(t, cfg.AlertColumnMoves)
	require.Equal(t, []string{"Validation humaine", "Validation de fusion", "Validation produit", "Bloqué"}, cfg.HumanSteps)
	require.True(t, cfg.isHumanStep("  VALIDATION\t humaine "))
	require.True(t, cfg.isHumanStep("BLOQUÉ"))
	require.False(t, cfg.isHumanStep("Bloque"))

	cfg, err = loadConfig(map[string]any{"alert_human_steps": false, "human_steps": ", À   décider , "})
	require.NoError(t, err)
	require.False(t, cfg.AlertHumanSteps)
	require.Equal(t, []string{"À décider"}, cfg.HumanSteps)
	require.True(t, cfg.isHumanStep("à décider"))
	require.False(t, cfg.isHumanStep("Validation humaine"))
	require.Equal(t, parseHumanSteps(""), parseHumanSteps(", ,"))
}
