# R3.1 package spike (pm, 2026-11-04 16:47-16:55 WIB)

Install approved by the user 16:46 WIB ("ya"), in the clone `~/work/r31-spike` (commit `aaf3590`), never in the
repository or the slice worktree. Node v22.23.4, pnpm 11.20.0.

Command: `pnpm --dir ui add tailwindcss @tailwindcss/vite class-variance-authority clsx tailwind-merge
@radix-ui/react-select @radix-ui/react-toggle @radix-ui/react-toggle-group @radix-ui/react-collapsible
@radix-ui/react-separator @radix-ui/react-slot @fontsource/ibm-plex-sans @fontsource/ibm-plex-mono`

Resolved versions: @fontsource/ibm-plex-mono 5.3.0, @fontsource/ibm-plex-sans 5.3.0, @radix-ui/react-collapsible
1.2.1, @radix-ui/react-select 2.4.1, @radix-ui/react-separator 1.2.0, @radix-ui/react-slot 1.5.0,
@radix-ui/react-toggle 1.2.1, @radix-ui/react-toggle-group 1.2.1, @tailwindcss/vite 4.3.4,
class-variance-authority 0.7.1, clsx 2.1.1, tailwind-merge 3.7.0, tailwindcss 4.3.4 (+67 packages in the lock).
`pnpm add` put all of them in `dependencies`; the spec places `tailwindcss` and `@tailwindcss/vite` in
`devDependencies` (build tools). No `pnpm` key was added to `ui/package.json` and no `pnpm-workspace.yaml` was
needed (no build-script allow-list).

Spike code (clone only): `ui/src/spike.tsx` uses every Radix primitive, `cva`, `clsx`, `twMerge`; `ui/src/fonts.css`
has `@import "tailwindcss"` and five `@font-face` rules pointing at the latin `woff2` files (Sans 400/500/600,
Mono 400/500); `vite.config.ts` adds `tailwindcss()` and `assetsInlineLimit: 0`.

Build (`pnpm run build`, exit 0) emitted in `assets/`: five `.woff2` (`ibm-plex-{sans,mono}-latin-<w>-normal-<hash>.woff2`,
14.4K to 23.7K; no `.woff`, none inlined), one `index-*.css` (6.9K; its only `url()`s are the five fonts under
`/ui/assets/`), `index-*.js`, `vendor-*.js` (335K, was 214K), and a NEW chunk `rolldown-runtime-<hash>.js` (599B)
with a `modulepreload` link in `index.html`. The font names fit the `ASSET_RE` shape once `woff2` is allowed.

`python3 scripts/ui_checks.py` failures, all expected and named in the design note: package sets (choice 15) and
five `.woff2` "unexpected file" (choice 14). The runtime chunk passed as an app chunk.

`FORBIDDEN_VENDOR` scan of the vendor chunk: `outerHTML` 0, `insertAdjacentHTML` 0, `createContextualFragment` 0,
`DOMParser` 0, `document.write` 0, `eval(` 0, `new Function` 0 (allowed names: `innerHTML` 5,
`dangerouslySetInnerHTML` 14). App and runtime chunks: no `FORBIDDEN_APP` construct. External URLs in the chunks:
only the w3.org namespace strings of React DOM.

Result: no package hits the guard; the list above is the exact list for the spec.
