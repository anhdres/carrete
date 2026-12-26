# Building Carrete and helping

## Help wanted

- **Translations.** The manual and the program were translated without review by native speakers of German, French, Chinese or Japanese. The program's texts are in [`web/i18n.js`](web/i18n.js), and the manuals are the `README.*.md` files.
- **Gamepads.** They have only been tested with a simulated one. Tell us which one you have and what works.

## Build it yourself

You need [Go](https://go.dev/dl/), at the version in `go.mod` or later. From Linux, macOS, or Git Bash on Windows:

```sh
sh build.sh       # Windows: dist/Carrete.exe
sh build-mac.sh   # Mac: dist/Carrete.app and dist/Carrete-mac.zip
```

The Mac version also needs `codesign`, which comes with macOS, or [`rcodesign`](https://github.com/indygreg/apple-platform-rs) on other systems.

To run the tests, use `go test ./...`. On Linux, `go run . /path/to/photos` prints an address to open in a browser, which is handy for working on the pages. With `CARRETE_SCREENS=2` before it, the button for a second screen is there too, and opens a window.

## Release a version

1. Change the number in `main.go`, `winres/winres.json` and `tools/macapp/main.go`. A test checks that the three agree.
2. Build both programs and publish a release with `Carrete-win.zip` and `Carrete-mac.zip`. Its tag has to be the same number with a `v`, such as `v1.5.0`: the program compares it with its own to announce a new version. Drafts and pre-releases are not announced.

To see the notice, build a program that believes it is older: `go run -ldflags "-X main.version=0.9.0" . /path/to/photos`.

## What is in each file

| File | What it does |
| --- | --- |
| `main.go` | Finds the photos and serves them to the pages, from a small server that only your own computer can reach |
| `turn.go` | Saves a turn in a photo or video |
| `update.go` | Asks GitHub whether there is a newer release |
| `cast.go`, `cast_stream.go`, `cast_find.go` | Cast: finds the televisions, talks to the chosen one and sends it the picture, with a silent sound track |
| `shell_windows.go`, `shell_darwin.go` | What each system needs of its own: the window, the monitors and the folder dialog |
| `wall_windows.go` | The window for the projection, on Windows (the Mac's is in `shell_darwin.go`) |
| `web/render.js` | Draws the slide and the film, in WebGL |
| `web/app.js` | Runs the projector: times, sounds and controls |
| `web/cast.js`, `web/cast-clock.js` | The projection for a television, compressed here, and the menu while it lasts |
| `web/wall.js`, `web/wall.html` | The projection in a window of its own, on another screen or beside the menu |
| `web/menu.js`, `web/drawing.js`, `web/changer.js` | The menu and its drawings |
| `web/gamepad.js` | Gamepad controls |
| `web/i18n.js` | The texts, in six languages |
| `tools/make_sounds.py` | Makes the sounds, those of the menu too (needs Python with numpy and scipy) |
| `tools/macapp` | Puts the Mac app together |

On Windows, the pages are shown with Microsoft Edge WebView2, which most computers already have. Without it, Carrete opens in Edge or in your default browser. On a Mac, they are shown with WebKit.

Settings are kept in `%AppData%\Carrete` on Windows and in `~/Library/Application Support/Carrete` on a Mac. If something goes wrong, the program writes it in `carrete.log` in that same folder on Windows, and in `~/Library/Logs/Carrete.log` on a Mac. What happens while casting is in `cast.log`, beside the settings. They can include names of photos: look at them before you share them.

## License of what you send

Contributions are under the same license as the program, the [GNU GPL, version 3](LICENSE), with the terms in [NOTICE.md](NOTICE.md).
