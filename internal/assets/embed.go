package assets

import _ "embed"

//go:embed icon.png
var AppIconPNG []byte

//go:embed tray_template.png
var TrayTemplatePNG []byte

// Licenses are those of the app and of the open-source code in it, each after a line that begins with
// "=== " and says whose it is. TestLicenses keeps them complete.
//
//go:embed licenses.txt
var Licenses string
