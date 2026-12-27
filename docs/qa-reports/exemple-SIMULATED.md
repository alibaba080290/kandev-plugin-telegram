# Rapport de recette SIMULATED (SIMULÉ)

Résultat global `passed`

Backend Go : état `passed`, code de sortie `0`, réussis 284, échecs 0, ignorés 0

- SHA testé `dc97fef5ac5b6caaaac39a3efe1b2667abe8f402`
- SDK `2d93502c256780e1f3d9df4348dafbd97b584188`
- Image `sha256:6c84d962396dfb090cedb41e7ec9e9f979888641bb159a317a2bcb11c4f99bd5`
- Version du plugin `0.4.0`
- Reçu Go Backend mis à jour le 2026-12-24T11:54:03Z
- Snapshot `6df487c55bdfa1f1d6b43807cbfb5e8034fb18fbceda3520b61103c2fc5900c6`
- Journal Go Backend `7e07d749c11963ce36ba52c8da6c27970e28c7cdd167340e4c315e97dbffa108`
- Empreinte du rapport (`receipt_sha256`) `39f84523a93eea3c1a478496e57da6c6f696a5df3987c37a89d9d4325fb2e464`

| Scénario | SIMULÉ | RÉEL |
| --- | --- | --- |
| TestSmokeSim_A03_MenuEtMessageDeTest | passed | À recetter |
| TestSmokeSim_A04_A05_A07_A08_Boutons | passed | À recetter |
| TestSmokeSim_A06_Consultation | passed | À recetter |
| TestSmokeSim_A09_Rafale | passed | À recetter |
| TestSmokeSim_A10_RepliEtTroncature | passed | À recetter |
| TestSmokeSim_A11_A12_A13_Refus | passed | À recetter |
| TestSmokeSim_A14_A15_Rejeu | passed | À recetter |
| TestSmokeSim_B01_B02_B04_B05_AvisConsultatif | passed | À recetter |
| TestSmokeSim_B03_B06_B07_ExpirationEtReponsesLibres | passed | À recetter |
| TestSmokeSim_C02_C03_C04_C05_C06_ProjetEtAide | passed | À recetter |
| TestSmokeSim_C03_ProjetTronque | passed | À recetter |
| TestSmokeSim_Transport | passed | À recetter |

## Tests hors scénarios en échec

aucun

## Tests hors scénarios ignorés

aucun

Faux Bot API et double du SDK. Réserves de recette RÉEL ouvertes.

Reproduction avec le SDK épinglé et un environnement autorisant la boucle locale.

```sh
go test -count=1 -json -run '^TestSmokeSim_' ./server/...
```
