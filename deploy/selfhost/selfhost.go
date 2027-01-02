package selfhost

import "embed"

//go:embed compose.yml backup.sh restore.sh
var Files embed.FS
