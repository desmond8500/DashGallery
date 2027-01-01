# DashGallery

Galerie locale pour un dossier d'images et de vidéos, dans **une seule page web** : `index.html`.
Aucun serveur, aucune installation, aucune connexion nécessaire (Vue est intégré à la page).

## Utiliser

Ouvrez `index.html` dans le navigateur, puis « Choisir un dossier ».

- **Chrome / Edge** : accès complet (renommer, déplacer, supprimer, base enregistrée dans le dossier).
- **Firefox / Safari** : fichiers en lecture seule, base enregistrée dans le navigateur.

## Application portable (Windows)

`DashGallery-<version>.exe` : un seul fichier, sans installation, qui affiche cette même page dans sa propre
fenêtre avec l'accès complet au disque, quel que soit le navigateur habituel (Firefox compris).

- L'affichage utilise WebView2, le moteur web fourni avec Windows 10 et 11. S'il manque, la page s'ouvre dans le
  navigateur par défaut, toujours avec l'accès complet ; l'option `-navigateur` force ce mode.
- La base reste le fichier `index.json` du dossier ouvert : l'application et Chrome / Edge partagent la même.
- Les sauvegardes, les dossiers récents et le journal sont dans `%LocalAppData%\DashGallery`.
- La page dialogue avec un serveur local (`127.0.0.1:17843`) protégé par un jeton et limité aux dossiers choisis.

Construire (Go requis) : `app/build.sh`, qui produit `app/dist/DashGallery-<version>.exe` à partir de `index.html`.
Le code est dans `app/` ; `bridge.js` y fournit à la page l'équivalent de File System Access API.

## Galerie

Recherche, filtres (type, catégorie, tag, dossier), tri, visionneuse avec édition, sélection multiple
(catégorie, tags, déplacement, suppression).

- **Sans tag** (dans le filtre des tags) liste les fichiers à étiqueter. Après chaque enregistrement, la
  visionneuse passe au suivant.
- **Ranger par catégorie** déplace les fichiers affichés, ou la sélection, dans un dossier au nom de leur
  catégorie. Les dossiers manquants sont créés, et une catégorie peut être donnée aux fichiers qui n'en ont pas.

## Base de données

Bouton **🗄 Base de données** :

| Onglet | Rôle |
|---|---|
| Vue d'ensemble | statistiques, vérification et synchronisation avec le disque, export JSON / CSV, import JSON, vidage |
| Entrées | tableau modifiable : description, catégorie, tags |
| Catégories et tags | renommer, fusionner ou supprimer partout |
| Sauvegardes | créer, restaurer ; une sauvegarde automatique précède chaque opération qui efface des données |

La base est le fichier `index.json` du dossier ouvert. Un fichier déplacé en dehors de l'application garde
ses informations si son nom et sa taille permettent de le reconnaître sans ambiguïté.
Les sauvegardes et la liste des dossiers récents sont propres au navigateur utilisé.

## Versions

Le numéro de version est la constante `VERSION` de `index.html`. Pour publier une version : changer ce numéro,
ajouter sa section dans `CHANGELOG.md`, pousser sur `main`. GitHub Actions construit alors
`DashGallery-<version>.exe` et `DashGallery-<version>.html`, vérifie que l'application s'ouvre, puis crée la
[release](https://github.com/desmond8500/DashGallery/releases).
