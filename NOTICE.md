# Carrete

Copyright © 2026 anhdres

This program is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License, version 3, as published by the Free Software Foundation.

This program is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the [GNU General Public License](LICENSE) for more details.

SPDX-License-Identifier: `GPL-3.0-only`

## Additional terms, under section 7 of the license

**Credit to the author (section 7(b)).** If you convey this program or a work based on it, you must preserve this attribution in this file and in the Appropriate Legal Notices displayed by works containing it:

> Carrete, by anhdres

**Permission for the typeface.** As an additional permission, you may combine this program with the TeX Gyre Heros fonts in `web/`, or with modified versions of them, and convey the result, even though the fonts are under the GUST Font License and not under the GNU General Public License. The fonts themselves stay under their own license.

## What this does not cover

- The libraries and fonts of other authors, listed in `THIRD-PARTY-LICENSES.txt`.
- The images in `docs/`, credited in `docs/CREDITS.md`.
- The recordings of the slide changes and of the fan: `web/out1.wav` to `web/out5.wav`, `web/in1.wav` to `web/in5.wav` and `web/fan.wav`.

## The recordings

The sounds of the slide changes and of the fan come from a video of a Rollei P350A by **BeyondWind**: <https://www.youtube.com/watch?v=6yRI1__1d8A>. They were cut from it, cleaned of background noise and adjusted in volume for Carrete.

They belong to their author. They are not under the GNU General Public License, and this project cannot give anyone a license for them. The author was asked in a comment on the video and has not answered so far. If you are the author and want them credited in another way or taken out, please [open an issue](https://github.com/anhdres/carrete/issues) and it will be done.

`python3 tools/make_sounds.py --all` replaces them with synthetic sounds, for a copy of Carrete without them.

As an additional permission under section 7 of the license, you may combine this program with these recordings and convey the result. This permission is about Carrete's own code, and says nothing about the rights in the recordings.
