// macapp puts dist/Carrete.app and dist/Carrete-mac.zip together, for Apple silicon and Intel, from any system
// with Go. The program is signed without a developer's name, which is what a Mac needs to run it at all: with
// codesign on a Mac, and with rcodesign (https://github.com/indygreg/apple-platform-rs) elsewhere.
package main

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

const (
	app  = "dist/Carrete.app"
	file = app + "/Contents/MacOS/Carrete"
)

const plist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>Carrete</string>
	<key>CFBundleDisplayName</key><string>Carrete</string>
	<key>CFBundleIdentifier</key><string>io.github.anhdres.carrete</string>
	<key>CFBundleExecutable</key><string>Carrete</string>
	<key>CFBundleIconFile</key><string>Carrete</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
	<key>CFBundleShortVersionString</key><string>1.5.0</string>
	<key>CFBundleVersion</key><string>7</string>
	<key>CFBundleDevelopmentRegion</key><string>es</string>
	<key>CFBundleLocalizations</key>
	<array><string>es</string><string>en</string><string>de</string><string>fr</string><string>zh-Hans</string><string>ja</string></array>
	<key>LSMinimumSystemVersion</key><string>13.3</string>
	<key>LSApplicationCategoryType</key><string>public.app-category.photography</string>
	<key>NSPrincipalClass</key><string>NSApplication</string>
	<key>NSHighResolutionCapable</key><true/>
	<key>NSHumanReadableCopyright</key><string>anhdres, GPL 3.0</string>
	<!-- The page comes from the program itself, by http inside the computer. -->
	<key>NSAppTransportSecurity</key><dict><key>NSAllowsArbitraryLoads</key><true/></dict>
	<!-- To cast to a television. The Mac asks the person first, in the words of each language. -->
	<key>NSLocalNetworkUsageDescription</key><string>Carrete looks for televisions in your home network and sends them your slides.</string>
	<key>NSBonjourServices</key><array><string>_googlecast._tcp</string></array>
	<!-- A folder or a photo can be dropped on the icon. -->
	<key>CFBundleDocumentTypes</key>
	<array><dict>
		<key>CFBundleTypeName</key><string>Folder</string>
		<key>CFBundleTypeRole</key><string>Viewer</string>
		<key>LSHandlerRank</key><string>Alternate</string>
		<key>LSItemContentTypes</key><array><string>public.folder</string><string>public.image</string><string>public.movie</string></array>
	</dict></array>
</dict>
</plist>
`

// reason is what the Mac tells the person when it asks for the local network, in the other languages.
var reason = map[string]string{
	"es":      "Carrete busca televisores en su red doméstica y les envía sus diapositivas.",
	"de":      "Carrete sucht Fernseher in Ihrem Heimnetzwerk und sendet ihnen Ihre Dias.",
	"fr":      "Carrete recherche les téléviseurs de votre réseau domestique et leur envoie vos diapositives.",
	"zh-Hans": "Carrete 会在您的家庭网络中查找电视，并把幻灯片发送过去。",
	"ja":      "Carrete は、ご家庭のネットワークにあるテレビを探し、スライドを送ります。",
}

func words() {
	for language, text := range reason {
		dir := app + "/Contents/Resources/" + language + ".lproj"
		try(os.MkdirAll(dir, 0o755))
		try(os.WriteFile(dir+"/InfoPlist.strings", []byte(fmt.Sprintf("NSLocalNetworkUsageDescription = \"%s\";\n", text)), 0o644))
	}
}

func try(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(env []string, name string, args ...string) {
	c := exec.Command(name, args...)
	c.Env, c.Stdout, c.Stderr = append(os.Environ(), env...), os.Stdout, os.Stderr
	try(c.Run())
}

// universal joins the programs for each processor into one file.
func universal() {
	const align = 14
	kinds := []struct {
		arch     string
		cpu, sub uint32
	}{{"amd64", 0x01000007, 3}, {"arm64", 0x0100000C, 0}}
	head := binary.BigEndian.AppendUint32(nil, 0xCAFEBABE)
	head = binary.BigEndian.AppendUint32(head, uint32(len(kinds)))
	var body bytes.Buffer
	at := uint32(1 << align)
	for _, k := range kinds {
		part := "dist/carrete-" + k.arch
		run([]string{"GOOS=darwin", "GOARCH=" + k.arch, "CGO_ENABLED=0"}, "go", "build", "-trimpath", "-ldflags", "-s -w", "-o", part, ".")
		b, err := os.ReadFile(part)
		try(err)
		try(os.Remove(part))
		for _, v := range []uint32{k.cpu, k.sub, at, uint32(len(b)), align} {
			head = binary.BigEndian.AppendUint32(head, v)
		}
		body.Write(b)
		body.Write(make([]byte, -len(b)&(1<<align-1)))
		at = 1<<align + uint32(body.Len())
	}
	all := append(append(head, make([]byte, 1<<align-len(head))...), body.Bytes()...)
	try(os.WriteFile(file, all, 0o755))
}

// icon wraps the drawings, which are PNG, in the Mac's icon format.
func icon() {
	var body bytes.Buffer
	for _, p := range []struct{ kind, size string }{{"ic07", "128"}, {"ic08", "256"}, {"ic09", "512"}, {"ic10", "1024"}, {"ic11", "32"}, {"ic12", "64"}} {
		b, err := os.ReadFile("macres/icon-" + p.size + ".png")
		try(err)
		body.WriteString(p.kind)
		try(binary.Write(&body, binary.BigEndian, uint32(len(b)+8)))
		body.Write(b)
	}
	b := binary.BigEndian.AppendUint32([]byte("icns"), uint32(body.Len()+8))
	try(os.WriteFile(app+"/Contents/Resources/Carrete.icns", append(b, body.Bytes()...), 0o644))
}

func pack() {
	f, err := os.Create("dist/Carrete-mac.zip")
	try(err)
	z := zip.NewWriter(f)
	z.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.BestCompression) })
	try(filepath.Walk(app, func(p string, st os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		h, err := zip.FileInfoHeader(st)
		if err != nil {
			return err
		}
		name, _ := filepath.Rel("dist", p)
		h.Name = filepath.ToSlash(name)
		h.SetMode(0o644)
		if st.IsDir() {
			h.Name += "/"
			h.SetMode(os.ModeDir | 0o755)
		} else if h.Method = zip.Deflate; p == filepath.FromSlash(file) {
			h.SetMode(0o755) // also when it is put together on Windows
		}
		w, err := z.CreateHeader(h)
		if err != nil || st.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err == nil {
			_, err = w.Write(b)
		}
		return err
	}))
	try(z.Close())
	try(f.Close())
}

func main() {
	try(os.RemoveAll(app))
	try(os.MkdirAll(app+"/Contents/MacOS", 0o755))
	try(os.MkdirAll(app+"/Contents/Resources", 0o755))
	try(os.WriteFile(app+"/Contents/Info.plist", []byte(plist), 0o644))
	words()
	icon()
	universal()
	if _, err := exec.LookPath("codesign"); err == nil {
		run(nil, "codesign", "--force", "--sign", "-", app)
	} else {
		run(nil, "rcodesign", "sign", app)
	}
	pack()
	fmt.Println(app, "and dist/Carrete-mac.zip are ready")
}
