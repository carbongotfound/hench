// Puts the icon and the version into rsrc_windows_amd64.syso, which Windows shows under Properties.
// Run it here after changing the version or the icon: go mod tidy && go run .
package main

import (
	"fmt"
	"os"
	"regexp"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func ck(e error) {
	if e != nil {
		panic(e)
	}
}

func main() {
	rs := winres.ResourceSet{}
	f, err := os.Open("../../icon.ico")
	ck(err)
	ic, err := winres.LoadICO(f)
	ck(err)
	ck(rs.SetIcon(winres.ID(1), ic))
	rs.SetManifest(winres.AppManifest{ExecutionLevel: winres.AsInvoker, DPIAwareness: winres.DPIPerMonitorV2, UseCommonControlsV6: true, LongPathAware: true})
	src, err := os.ReadFile("../../main.go")
	ck(err)
	v := string(regexp.MustCompile(`const version = "([\d.]+)"`).FindSubmatch(src)[1])
	var n [4]uint16
	fmt.Sscanf(v, "%d.%d.%d", &n[0], &n[1], &n[2])
	vi := version.Info{FileVersion: n, ProductVersion: n}
	for k, v := range map[string]string{"ProductName": "Hench", "FileDescription": "Hench", "FileVersion": v, "ProductVersion": v, "OriginalFilename": "Hench.exe"} {
		ck(vi.Set(0x409, k, v))
	}
	rs.SetVersionInfo(vi)
	out, err := os.Create("../../rsrc_windows_amd64.syso")
	ck(err)
	ck(rs.WriteObject(out, winres.ArchAMD64))
	ck(out.Close())
}
