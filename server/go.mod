module fireproxy/server

go 1.26.0

require (
	fireproxy/pkg v0.0.0
	github.com/coreos/go-oidc/v3 v3.22.0
	github.com/gorilla/websocket v1.5.3
	github.com/oschwald/geoip2-golang v1.13.0
	golang.org/x/net v0.65.0
	golang.org/x/oauth2 v0.36.0
	modernc.org/sqlite v1.64.0
)

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/go-jose/go-jose/v4 v4.1.8 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/oschwald/maxminddb-golang v1.13.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/sys v0.51.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

replace fireproxy/pkg => ../pkg
