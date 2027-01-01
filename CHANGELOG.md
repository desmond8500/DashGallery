# Versions

Chaque section donne les notes de la release correspondante.

## 2.2.0

### Nouveautés
- **Application portable Windows** : `DashGallery-2.2.0.exe`, un seul fichier sans installation, avec l'accès complet au disque quel que soit le navigateur habituel (Firefox compris).
- Filtre « Sans tag ».
- « Ranger par catégorie » : déplace les fichiers dans le dossier de leur catégorie, créé s'il n'existe pas.
- Une seule page web, avec la gestion de la base de données (`index.json`).

### Fichiers
- `DashGallery-2.2.0.exe` : application pour Windows 10 et 11 (64 bits).
- `DashGallery-2.2.0.html` : la page seule, à ouvrir dans Chrome ou Edge (lecture seule dans Firefox et Safari).

### À savoir
- L'ouverture de la fenêtre est vérifiée automatiquement sur Windows Server avant publication ; elle n'a pas encore été confirmée sur Windows 10 ou 11. Si le moteur WebView2 est absent, la galerie s'ouvre dans le navigateur par défaut.
- L'application n'est pas signée : Windows peut afficher un avertissement au premier lancement.
