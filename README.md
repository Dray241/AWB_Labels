# AWB_Labels
Create sheets of AWB's for our daily shipment.

## Using the app

1. Open **AWB-Label-Maker.exe** (you'll get it from whoever runs this repo).
2. If Windows shows "Windows protected your PC", click **More info → Run anyway**.
3. The first time, it sets itself up and puts a red **AWB Label Maker** icon on your Desktop and in the Start menu. The file you opened is cleaned up automatically. From then on, use that icon.
4. Type the AWB number, pick a day if you want one, and click **Download PDF**. You get one page with 15 labels.
5. Print at **100% / actual size** on the colored label stock.

When a new version is out, a red bar appears at the top of the app. Click **Update now** and it updates itself.

## Releasing an update

1. Make the change in this repo (most changes are in `page/index.html`).
2. Go to **Releases → Draft a new release**.
3. Create a new tag with a higher number than the last one, like `v1.2.0`.
4. Add a title and a short note on what changed (the first few lines show in the app's update bar), then **Publish release**.
5. GitHub builds the .exe and attaches it to the release in about a minute (see the **Actions** tab).

Pushing a tag like `v1.2.0` does the same thing: GitHub creates the release from the tag's message and attaches the .exe.

Everyone's app shows the update the next time they open it.

## What's in here

| Path | What it is |
| --- | --- |
| `page/index.html` | The label page: layout, label size, colors, light/dark mode |
| `page/logo.png` | Logo in the top bar |
| `page/favicon.png`, `assets/` | App icon (`assets/icon.ico` is built into the .exe via `rsrc_windows_amd64.syso`) |
| `page/vendor/` | Barcode and PDF libraries, kept here so the app works offline |
| `main.go`, `install.go`, `shortcut.go`, `platform_*.go` | The small program that sets itself up, opens the page and handles updates |
| `.github/workflows/release.yml` | Builds the .exe when a release is published |
