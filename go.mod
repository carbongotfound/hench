module hench

go 1.27.5

require (
	github.com/jchv/go-webview2 v0.0.0
	github.com/jchv/go-winloader v0.0.0
	github.com/ledongthuc/pdf v0.0.0
	golang.org/x/sys v0.0.0
	golang.org/x/text v0.34.0
)

replace github.com/ledongthuc/pdf => ../src/pdf

replace github.com/jchv/go-webview2 => ../src/go-webview2

replace github.com/jchv/go-winloader => ../src/go-winloader

replace golang.org/x/sys => ../src/sys

replace golang.org/x/text => ../src/text
