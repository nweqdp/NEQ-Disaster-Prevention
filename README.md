# NEQ-Disaster Prevention v2.0Beta1.0 Build 20

The [Wails project](desktop/wails.json) uses the Go services in `internal/` and the React UI in `app/`. Map data is in `public/` and station mappings are in `config/`.

## Windows build

Install Go 1.25, Node.js 22.13 or later, and Wails CLI v2.15.0. Run `./build-windows.ps1` in PowerShell at the repository root. It builds the frontend, embeds the assets and writes the EXE to `desktop/build/bin/`. The app uses WebView2. For the NSIS script in `installer/`, pass the EXE directory to makensis with `/DSOURCE=...`.

## Data sources

Map boundaries use [geoBoundaries gbOpen](https://www.geoboundaries.org/) under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). Earthquake and tsunami geometry comes from [JMA GIS data](https://www.data.jma.go.jp/developer/gis.html). See the Kmoni station and palette licenses in `config/` and [NIED's Kmoni usage information](https://www.kyoshin.bosai.go.jp/ja/about_kmoni/).
