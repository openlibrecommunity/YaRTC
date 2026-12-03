package dashboard

import _ "embed"

//go:embed index.html
var page string

//go:embed app.js
var script string

//go:embed style.css
var style string

//go:embed qr.js
var qrJS []byte
