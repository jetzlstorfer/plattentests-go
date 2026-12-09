import { cp, mkdir, readFile, writeFile } from "node:fs/promises";
import { createHash } from "node:crypto";
import { build } from "esbuild";

await mkdir("dist", { recursive: true });
await build({
  entryPoints: ["js/app.js"],
  bundle: true,
  format: "esm",
  external: ["./auth.bundle.js"],
  outfile: "dist/app.bundle.js"
});
await build({
  entryPoints: ["js/auth.js"],
  bundle: true,
  format: "esm",
  outfile: "dist/auth.bundle.js"
});

for (const file of ["index.html", "manifest.webmanifest", "staticwebapp.config.json", "styles.css"]) {
  await cp(file, `dist/${file}`);
}
await cp("icons", "dist/icons", { recursive: true });

const config = {
  apiBaseUrl: process.env.PWA_API_BASE_URL || "",
  snapshotBaseUrl: process.env.PWA_SNAPSHOT_BASE_URL || "",
  spotifyPlaylistId: process.env.PWA_SPOTIFY_PLAYLIST_ID || "2Bc5TRdMTj6OHwt32x5T6Y",
  msal: {
    clientId: process.env.PWA_CLIENT_ID || "",
    authority: process.env.PWA_AUTHORITY || "",
    apiScope: process.env.PWA_API_SCOPE || "",
    redirectUri: process.env.PWA_REDIRECT_URI || ""
  }
};
await writeFile("dist/config.js", `globalThis.APP_CONFIG = Object.freeze(${JSON.stringify(config)});\n`);

const shellFiles = [
  "dist/index.html",
  "dist/config.js",
  "dist/manifest.webmanifest",
  "dist/styles.css",
  "dist/app.bundle.js",
  "dist/auth.bundle.js",
  "dist/icons/icon.svg",
  "dist/icons/icon-maskable.svg"
];
const hash = createHash("sha256");
for (const file of shellFiles) hash.update(await readFile(file));
const buildID = hash.digest("hex").slice(0, 12);
const serviceWorker = (await readFile("sw.js", "utf8")).replace("__BUILD_ID__", buildID);
await writeFile("dist/sw.js", serviceWorker);
