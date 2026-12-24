# Rapport de recette SIMULATED (SIMULÉ)

- SHA testé `c8660498d3c73242b3c43ddd933c94c7005d3834`
- SDK `2d93502c256780e1f3d9df4348dafbd97b584188`
- Image `sha256:6c84d962396dfb090cedb41e7ec9e9f979888641bb159a317a2bcb11c4f99bd5`
- Version du plugin `0.4.0`
- Reçu Go Backend mis à jour le 2026-12-24T08:29:22Z
- Snapshot `c5a8f0f2927b916aa460b2cf108d2e46c7a4142c9a76c944e3d651d2c81bac71`
- Journal Go Backend `df0adf0fa68b6b64c34c5b31b37f3c736d135e05b472c5d5a648ba2fec50a388`
- Empreinte du rapport (`receipt_sha256`) `592af2dc35a9e570a1f94cbbaec5636fe88a407c097de3366274822549b25c90`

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

Faux Bot API et double du SDK. Réserves de recette RÉEL ouvertes.

Reproduction avec le SDK épinglé et un environnement autorisant la boucle locale.

```sh
go test -count=1 -json -run '^TestSmokeSim_' ./server/...
```
