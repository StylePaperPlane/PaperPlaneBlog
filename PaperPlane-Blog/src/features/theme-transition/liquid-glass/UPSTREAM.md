# Liquid Glass UI Sweep

The renderer files in this directory come from the [Liquid Glass UI Sweep registry](https://liquidglass.onemorethink.dev/r/sweep.json). The parent `animateThemeChange.ts` adapts the colors and band settings from the upstream site's [`src/site/theme.ts`](https://github.com/bilalgursen/liquid-glass/blob/868fd3a1a9a08cc51ad6b99545fc81614a2ce131/src/site/theme.ts), with a shorter duration for the blog.

See `LICENSE` and the copyright notices in the wave renderer and model.

The blog's band accepts an `AbortSignal` to clean up an in-flight transition when the application unmounts.

The canvas snapshot keeps sticky elements in their containing stacking order so the homepage cover stays above its sticky article feed.

The snapshot also paints visible children of the zero-height fixed navigation wrapper.

The blog renders one top-to-bottom band with a curved mask over an inert, scroll-synchronized copy in the old theme. The live page handles input and applies the new theme. Both theme controls are disabled during playback. The local lens uses the browser-composited backdrop so masks, translucency, and stacking remain intact as the page moves. Chromium receives SVG displacement and other engines receive a light backdrop blur.

The upstream `GlassLayer` and `GlassSwap` from revision `868fd3a1` also power the blog's tinted pagination button. The blog provides the native button and applies its theme tokens.
