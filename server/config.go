package main

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// config is the operator settings from manifest.yaml's config_schema. kandev
// restarts the plugin when they are saved, so it is read once at startup.
type config struct {
	BotToken          string
	AllowedUserIDs    []int64
	KandevURL         string
	TaskTimezone      *time.Location
	AlertInteractions bool
	AlertCompleted    bool
	AlertFailed       bool
	AlertReview       bool
	AlertColumnMoves  bool
	AlertHumanSteps   bool
	HumanSteps        []string
	FeedbackWake      bool
	// QuietHours is nil when quiet hours are off.
	QuietHours *quietHours
	// AlertWorkflows are lowercased workflow names; empty means all.
	AlertWorkflows []string
}

// loadConfig parses the raw GetConfig map. Defaults mirror the manifest
// because a field the operator never saved is absent from the map.
func loadConfig(raw map[string]any) (config, error) {
	cfg := config{
		BotToken:          configString(raw, "bot_token"),
		AlertInteractions: configBool(raw, "alert_interactions", true),
		AlertCompleted:    configBool(raw, "alert_completed", true),
		AlertFailed:       configBool(raw, "alert_failed", true),
		AlertReview:       configBool(raw, "alert_review", false),
		AlertColumnMoves:  configBool(raw, "alert_column_moves", false),
		AlertHumanSteps:   configBool(raw, "alert_human_steps", true),
		HumanSteps:        parseHumanSteps(configString(raw, "human_steps")),
		FeedbackWake:      configBool(raw, "feedback_wake", false),
	}

	ids, err := parseUserIDs(configString(raw, "allowed_user_ids"))
	if err != nil {
		return config{}, err
	}
	cfg.AllowedUserIDs = ids

	base, err := parseKandevURL(configString(raw, "kandev_url"))
	if err != nil {
		return config{}, err
	}
	cfg.KandevURL = base

	timezone := configString(raw, "timezone")
	if timezone == "" {
		timezone = defaultTimezone
	}
	cfg.TaskTimezone, _ = time.LoadLocation(timezone)
	if value := configString(raw, "quiet_hours"); value != "" {
		quiet, err := parseQuietHours(value, timezone)
		if err != nil {
			return config{}, err
		}
		cfg.QuietHours = quiet
	}
	cfg.AlertWorkflows = parseWorkflowFilter(configString(raw, "alert_workflows"))
	return cfg, nil
}

const defaultHumanSteps = "Validation humaine, Validation de fusion, Validation produit, Bloqué"

func parseHumanSteps(value string) []string {
	var names []string
	for _, part := range strings.Split(value, ",") {
		if name := strings.Join(strings.Fields(part), " "); name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return strings.Split(defaultHumanSteps, ", ")
	}
	return names
}

func normalizeStepName(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), ""))
}

func (c config) isHumanStep(name string) bool {
	normalized := normalizeStepName(name)
	for _, step := range c.HumanSteps {
		if normalized == normalizeStepName(step) {
			return true
		}
	}
	return false
}

// missingSettings lists the settings the bot cannot run without.
func (c config) missingSettings() []string {
	var missing []string
	if c.BotToken == "" {
		missing = append(missing, "bot_token")
	}
	return missing
}

func (c config) isAllowed(userID int64) bool {
	for _, id := range c.AllowedUserIDs {
		if id == userID {
			return true
		}
	}
	return false
}

func parseUserIDs(raw string) ([]int64, error) {
	var ids []int64
	seen := map[int64]bool{}
	entry := 0
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		entry++
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id <= 0 {
			// Never echo the entry: a bot token pasted here by mistake would
			// reach the settings card and bot_status.
			return nil, fmt.Errorf("allowed_user_ids: l’entrée %d doit être un identifiant Telegram numérique", entry)
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func parseKandevURL(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	// Errors name what is wrong and never echo raw: it may carry credentials,
	// and the message reaches the settings card and bot_status.
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return "", errors.New("kandev_url: saisissez une URL valide, par exemple https://kandev.example")
	case u.Scheme != "http" && u.Scheme != "https":
		return "", errors.New("kandev_url: utilisez http ou https, par exemple https://kandev.example")
	case u.Host == "":
		return "", errors.New("kandev_url: indiquez un hôte, par exemple https://kandev.example")
	// Credentials would end up in every alert button; a query or fragment
	// would break the /t/<id> links appended to the base.
	case u.User != nil:
		return "", errors.New("kandev_url: retirez le nom d’utilisateur et le mot de passe")
	case u.RawQuery != "" || u.ForceQuery:
		return "", errors.New("kandev_url: retirez les paramètres de requête")
	case u.Fragment != "" || strings.Contains(raw, "#"):
		return "", errors.New("kandev_url: retirez le fragment")
	}
	return strings.TrimRight(raw, "/"), nil
}

// warnings lists settings that are valid but probably not what the operator
// wants. They are shown in the status card, never treated as errors.
func (c config) warnings() []string {
	if c.KandevURL == "" {
		return nil
	}
	u, err := url.Parse(c.KandevURL)
	if err != nil {
		return nil
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback()) {
		return []string{"kandev_url pointe vers cet ordinateur. Utilisez une adresse accessible depuis le téléphone pour ouvrir les liens."}
	}
	return nil
}

func configString(raw map[string]any, key string) string {
	s, _ := raw[key].(string)
	return strings.TrimSpace(s)
}

func configBool(raw map[string]any, key string, fallback bool) bool {
	if b, ok := raw[key].(bool); ok {
		return b
	}
	return fallback
}
