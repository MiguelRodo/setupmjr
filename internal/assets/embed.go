package assets

import (
	"embed"
)

//go:embed bashrc.d/*
var FS embed.FS
