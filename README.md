# IAFlow

Un CLI Go pour installer un workflow Codex dans un dépôt, suivre ses adaptations locales et proposer une amélioration au catalogue commun. Le binaire contient trois skills de planification, réalisation et revue, deux profils d’agents et un fichier AGENTS.md.

## Installer

Téléchargez le binaire de votre système dans les [versions GitHub](https://github.com/bouquetf/iaflow/releases). Comparez son empreinte avec SHA256SUMS, renommez-le en `iaflow` ou `iaflow.exe` et placez-le dans votre PATH. Sous Linux ou macOS, rendez-le exécutable avec `chmod +x iaflow`. Le nom darwin désigne macOS.

Sur Windows x64, dans le dossier du téléchargement, vérifiez l’empreinte avec PowerShell.

```powershell
Get-FileHash .\iaflow-windows-amd64.exe -Algorithm SHA256
```

Vous pouvez aussi compiler depuis un clone avec Go 1.25 ou supérieur.

```sh
go build -trimpath -ldflags="-s -w" -o iaflow .
```

Sous Windows, utilisez `-o iaflow.exe`. Aucune dépendance Go externe. Git est requis pour produire des correctifs et fusionner des modifications concurrentes.

## Équiper un projet

Depuis la racine du projet cible, sur une branche dédiée, lancez les commandes suivantes.

```sh
iaflow init --dry-run
iaflow init
iaflow doctor
git status --short
```

Si le projet possède déjà son propre AGENTS.md, utilisez `iaflow init --skip-agents-md`. Ce choix persiste lors des mises à jour. Référencez alors les skills dans vos consignes existantes. IAFlow refuse les collisions avec des fichiers différents. Il peut adopter un fichier identique.

Relisez puis versionnez les fichiers créés dans `.agents/skills/`, `.codex/agents/`, `.iaflow/workflow.lock` et, le cas échéant, `AGENTS.md`. Le verrou contient le texte original du catalogue installé, ce qui facilite la comparaison hors ligne. Les membres de l’équipe retrouvent les consignes au clonage sans installer le CLI.

Dans Codex, essayez « Utilise iaflow-plan pour préparer l’ajout d’un filtre par date, avec les cas limites et les tests ». Après réalisation avec iaflow-build, demandez une revue avec iaflow-review. Les profils iaflow_builder et iaflow_reviewer permettent de séparer les rôles quand la délégation est autorisée. Le CLI installe les consignes. Leur exécution relève de l’assistant et de vos règles de projet.

## Faire évoluer le workflow

Modifiez un skill dans le projet et testez-le sur un cas réel. `iaflow status` compare les fichiers suivis à la base installée. `iaflow doctor` contrôle la structure du verrou et la présence des fichiers. Les adaptations locales sont admises. `iaflow diff` affiche les différences suivies.

Pour transmettre uniquement le skill choisi, suivez le [guide de contribution](CONTRIBUTING.md). Aucun envoi réseau automatique.

## Adopter une nouvelle version

Conservez d’abord vos changements dans Git, remplacez le binaire par la version choisie puis exécutez les commandes suivantes.

```sh
iaflow version
iaflow update --dry-run
iaflow update
iaflow doctor
git diff
```

Le catalogue cible est celui du binaire, même si sa version est antérieure. Les changements locaux sont conservés si la base reste identique. Pour deux modifications du même texte, Git tente une fusion à trois versions. Un conflit bloque le plan entier avant écriture. Pour le résoudre, sauvegardez votre adaptation dans Git, restaurez le texte de base depuis le verrou, appliquez la mise à jour puis reportez les changements utiles. Relisez aussi les fusions automatiques.

En cas d’erreur d’écriture, IAFlow tente de restaurer les fichiers précédents. Évitez les écritures concurrentes. Une interruption brutale peut laisser des fichiers temporaires ou un état partiel. Utilisez Git pour restaurer ensemble le verrou et les fichiers suivis. Utilisez un système de fichiers local acceptant les liens physiques.

## Périmètre de la 0.1

Le catalogue générique est autonome. Il ne contient ni les scripts Python, ni la configuration Jenkins, ni les règles métier d’IA Cockpit. Il n’exécute pas de pipeline et ne publie aucune contribution. Le verrou et les consignes font partie du code de confiance du projet. Inspectez-les avant utilisation.

Voir le [journal des versions](CHANGELOG.md).
