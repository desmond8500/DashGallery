# DashGallery

Galerie locale pour un dossier d'images et de vidéos, dans **une seule page web** : `index.html`.
Aucun serveur, aucune installation, aucune connexion nécessaire (Vue est intégré à la page).

## Utiliser

Ouvrez `index.html` dans le navigateur, puis « Choisir un dossier ».

- **Chrome / Edge** : accès complet (renommer, déplacer, supprimer, base enregistrée dans le dossier).
- **Firefox / Safari** : fichiers en lecture seule, base enregistrée dans le navigateur.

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

Le numéro de version est la constante `VERSION` de `index.html`. Le build d'une version est une copie de
cette page nommée `DashGallery-<version>.html`, à joindre à la
[release](https://github.com/desmond8500/DashGallery/releases) correspondante.
