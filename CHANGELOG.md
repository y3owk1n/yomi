# Changelog

## [0.1.8](https://github.com/y3owk1n/yomi/compare/v0.1.7...v0.1.8) (2026-12-30)


### Bug Fixes

* read windows beside a wider page ([#114](https://github.com/y3owk1n/yomi/issues/114)) ([4b1ba1a](https://github.com/y3owk1n/yomi/commit/4b1ba1aa7ab7540bc908eac69556073bd45f237a))

## [0.1.7](https://github.com/y3owk1n/yomi/compare/v0.1.6...v0.1.7) (2026-12-27)


### Performance Improvements

* prepare lines on plain backgrounds faster ([#109](https://github.com/y3owk1n/yomi/issues/109)) ([912318c](https://github.com/y3owk1n/yomi/commit/912318c95ae065886be860dd8f55cbf346030cde))
* try fewer lines as large CJK headings ([#111](https://github.com/y3owk1n/yomi/issues/111)) ([a81f331](https://github.com/y3owk1n/yomi/commit/a81f331e1ab519d24bebb3c8c73d96c6951bba01))

## [0.1.6](https://github.com/y3owk1n/yomi/compare/v0.1.5...v0.1.6) (2026-12-27)


### Features

* **models:** read italics with a model of their own ([#99](https://github.com/y3owk1n/yomi/issues/99)) ([0b2e15b](https://github.com/y3owk1n/yomi/commit/0b2e15b3679bc5e92c5f80971961cf654e090d0b))


### Bug Fixes

* read a frame the same way each time ([#100](https://github.com/y3owk1n/yomi/issues/100)) ([b3ad6ea](https://github.com/y3owk1n/yomi/commit/b3ad6eae634a2ff41d70716b6378f32ffda1bf1d))
* read a long vowel mark in a large heading ([#97](https://github.com/y3owk1n/yomi/issues/97)) ([8ea8379](https://github.com/y3owk1n/yomi/commit/8ea83792c2ce882767444d859d1e678adf314176))
* read bold headings in a banner whole ([#91](https://github.com/y3owk1n/yomi/issues/91)) ([07174f2](https://github.com/y3owk1n/yomi/commit/07174f251a206ac38fb6724c4a583b0cd478f783))
* read headings on gradients that cross the page's luma ([#102](https://github.com/y3owk1n/yomi/issues/102)) ([765a946](https://github.com/y3owk1n/yomi/commit/765a9461c93c0a53c9c8774cd8cbb9bb9dc5ef24))
* read headings whole when their pieces share a letter ([#103](https://github.com/y3owk1n/yomi/issues/103)) ([aefbc09](https://github.com/y3owk1n/yomi/commit/aefbc096f7c3737ad026a8de514f61d0c19e0951))
* read headings with more Latin than CJK whole ([#96](https://github.com/y3owk1n/yomi/issues/96)) ([2469445](https://github.com/y3owk1n/yomi/commit/2469445c8a19d06f33fc592b98f615cca80027cf))
* read highlighted words in Chinese and Japanese lines ([#104](https://github.com/y3owk1n/yomi/issues/104)) ([4dfddb5](https://github.com/y3owk1n/yomi/commit/4dfddb51bcfe8a15140ecbf7cd9e944954e4af26))
* read highlighted words on enlarged screens ([#107](https://github.com/y3owk1n/yomi/issues/107)) ([205d276](https://github.com/y3owk1n/yomi/commit/205d27677284f77b815f6933e7e60070334c385c))
* read highlighted words with small round corners ([#106](https://github.com/y3owk1n/yomi/issues/106)) ([18305a9](https://github.com/y3owk1n/yomi/commit/18305a9b4827b1e4b6bc5bbc36e7b27d477ded87))
* read large CJK headings on pages of another script ([#93](https://github.com/y3owk1n/yomi/issues/93)) ([9ba75cc](https://github.com/y3owk1n/yomi/commit/9ba75cc5c4a95af727e2daeeeee05d84c21ea02b))
* read mixed Latin and CJK lines on English pages ([#94](https://github.com/y3owk1n/yomi/issues/94)) ([51cbe82](https://github.com/y3owk1n/yomi/commit/51cbe82cf873076869d8008725dccc494a1d5db5))
* read no spaces around a highlight in Chinese and Japanese ([#105](https://github.com/y3owk1n/yomi/issues/105)) ([a1a4c98](https://github.com/y3owk1n/yomi/commit/a1a4c987672cd4ef4d1a033edcb1915681be2f35))
* read the italics of serif fonts ([#98](https://github.com/y3owk1n/yomi/issues/98)) ([98b85f0](https://github.com/y3owk1n/yomi/commit/98b85f0f619008c20cfcca5974d05912790d5dbc))
* read tight highlights on enlarged screens ([#108](https://github.com/y3owk1n/yomi/issues/108)) ([d13d63b](https://github.com/y3owk1n/yomi/commit/d13d63b345d0edafb1e7f54eda73d8162adc53a3))
* read two narrow letters side by side ([#95](https://github.com/y3owk1n/yomi/issues/95)) ([5be1d6e](https://github.com/y3owk1n/yomi/commit/5be1d6ea78414bad0e361b3601f47d2f76c2feda))
* read white headings on banners whole ([#101](https://github.com/y3owk1n/yomi/issues/101)) ([4fbdb3c](https://github.com/y3owk1n/yomi/commit/4fbdb3c09169e1a9940a49981dfa1df9e6df7886))

## [0.1.5](https://github.com/y3owk1n/yomi/compare/v0.1.4...v0.1.5) (2026-12-26)


### Bug Fixes

* keep a Chinese line in one script ([#89](https://github.com/y3owk1n/yomi/issues/89)) ([6fc465d](https://github.com/y3owk1n/yomi/commit/6fc465d5c0e7e2bd6ea23a141285e383d7f7e530))
* keep addresses and file names in one word ([#83](https://github.com/y3owk1n/yomi/issues/83)) ([b140c14](https://github.com/y3owk1n/yomi/commit/b140c143c8b60df4d58b11b63802bfdbf4634c57))
* keep Arabic lines that start low in one piece ([#80](https://github.com/y3owk1n/yomi/issues/80)) ([07980f7](https://github.com/y3owk1n/yomi/commit/07980f73ac5e69783c92cb3f796de188ab5d6551))
* keep Arabic vowel signs with their line ([#81](https://github.com/y3owk1n/yomi/issues/81)) ([ed5f141](https://github.com/y3owk1n/yomi/commit/ed5f141420835cf9d0644c1fe02e72e76dc19354))
* keep full stops inside names in CJK lines ([#88](https://github.com/y3owk1n/yomi/issues/88)) ([6f0e84e](https://github.com/y3owk1n/yomi/commit/6f0e84e4b9295805b9ff4624f7d10faf2cb8e9cf))
* keep Hindi and Arabic words from reading as a Latin letter ([#74](https://github.com/y3owk1n/yomi/issues/74)) ([cee64b4](https://github.com/y3owk1n/yomi/commit/cee64b4dd913c521cfa8f5d373017f9f0324f34d))
* keep lines whole at commas in fixed-width fonts ([#84](https://github.com/y3owk1n/yomi/issues/84)) ([5bc2648](https://github.com/y3owk1n/yomi/commit/5bc2648e83f36faee1f32186b3bdd7c28a961099))
* keep the comma at the end of a line ([#85](https://github.com/y3owk1n/yomi/issues/85)) ([7eb9a68](https://github.com/y3owk1n/yomi/commit/7eb9a684464ea3ddba632d633a966e5712f27ab9))
* keep the tail of an Arabic word with its word ([#75](https://github.com/y3owk1n/yomi/issues/75)) ([73be099](https://github.com/y3owk1n/yomi/commit/73be09905d4c43a10502bbc426f043d08641acc7))
* read headings of up to 96 px whole ([#79](https://github.com/y3owk1n/yomi/issues/79)) ([a9a4ad9](https://github.com/y3owk1n/yomi/commit/a9a4ad97a82e8987e36175d6b69830f90be59ad6))
* read Latin in CJK lines from its own crop ([#87](https://github.com/y3owk1n/yomi/issues/87)) ([5033835](https://github.com/y3owk1n/yomi/commit/5033835bf8e7521a5a7e79c559301a864345a667))
* read short words that stand alone in small type ([#76](https://github.com/y3owk1n/yomi/issues/76)) ([0044484](https://github.com/y3owk1n/yomi/commit/0044484d2596d4db29f32deea597cea144789d01))
* read the dots at the end of a line once ([#77](https://github.com/y3owk1n/yomi/issues/77)) ([b589c65](https://github.com/y3owk1n/yomi/commit/b589c659febe2b7fada9d4703b7b2aad67868aa5))
* read words on marks with room and rounder corners ([#72](https://github.com/y3owk1n/yomi/issues/72)) ([3fc5742](https://github.com/y3owk1n/yomi/commit/3fc5742634a493114fd46fffe43b1d6fefe98eaa))


### Performance Improvements

* read less twice on Arabic pages ([#78](https://github.com/y3owk1n/yomi/issues/78)) ([6997b3f](https://github.com/y3owk1n/yomi/commit/6997b3ff6cbfaa80cafc5174ddd9564861a2957e))

## [0.1.4](https://github.com/y3owk1n/yomi/compare/v0.1.3...v0.1.4) (2026-12-26)


### Features

* **models:** read more words with Arabic vowel signs ([#63](https://github.com/y3owk1n/yomi/issues/63)) ([8a5334c](https://github.com/y3owk1n/yomi/commit/8a5334c403067565ba405a744d2b5cfb5035eb87))
* **models:** read the German ß and the Turkish İ ([#67](https://github.com/y3owk1n/yomi/issues/67)) ([8c7e2ff](https://github.com/y3owk1n/yomi/commit/8c7e2ffa456a61dcf7b609d0308dc7a056e00b0c))


### Bug Fixes

* keep the full stop after a last r ([#69](https://github.com/y3owk1n/yomi/issues/69)) ([0f25a62](https://github.com/y3owk1n/yomi/commit/0f25a627562aef206cac3f045aaeaa51bd69efa7))
* read a headword with a false İ again ([#71](https://github.com/y3owk1n/yomi/issues/71)) ([49a8730](https://github.com/y3owk1n/yomi/commit/49a87303f063572deb12ed5c8cbd96166b3913b8))
* read bold headings on a gradient ([#57](https://github.com/y3owk1n/yomi/issues/57)) ([00fd117](https://github.com/y3owk1n/yomi/commit/00fd117f5061b3099df43941c33484321eafb9fa))
* read both slashes of a web address ([#66](https://github.com/y3owk1n/yomi/issues/66)) ([35947dc](https://github.com/y3owk1n/yomi/commit/35947dc90e6b22cdd20998d397a6ca4cab41b512))
* read more Arabic vowel signs ([#59](https://github.com/y3owk1n/yomi/issues/59)) ([2fb1500](https://github.com/y3owk1n/yomi/commit/2fb1500866c09a36883d9770302a4aad5027209d))
* read more words with several Arabic vowel signs ([#62](https://github.com/y3owk1n/yomi/issues/62)) ([2a3ce3d](https://github.com/y3owk1n/yomi/commit/2a3ce3dd0c208efd97bb6eb9f9d9e43218ba9d8b))
* read the capital I inside names ([#65](https://github.com/y3owk1n/yomi/issues/65)) ([704a7e8](https://github.com/y3owk1n/yomi/commit/704a7e8ec7add206afb5c2ccab12cedd3ef89cb3))
* read words on marks with round corners ([#60](https://github.com/y3owk1n/yomi/issues/60)) ([5240c81](https://github.com/y3owk1n/yomi/commit/5240c81b374c0a16d692b9b2e900924d1f76f5f2))
* stop adding vowel signs to plain Arabic words ([#64](https://github.com/y3owk1n/yomi/issues/64)) ([bc741fc](https://github.com/y3owk1n/yomi/commit/bc741fcf44e02e391705f9f1dfe0d6c257e3e0d5))
* tell the word so from the name s0 ([#68](https://github.com/y3owk1n/yomi/issues/68)) ([db2d5fa](https://github.com/y3owk1n/yomi/commit/db2d5faa0307779a306eab54b18672db277b77fb))

## [0.1.3](https://github.com/y3owk1n/yomi/compare/v0.1.2...v0.1.3) (2026-12-25)


### Features

* **models:** build the engine for any script with one call ([#42](https://github.com/y3owk1n/yomi/issues/42)) ([4f987f8](https://github.com/y3owk1n/yomi/commit/4f987f87e9dac34df1ffc138cbacde4ab3f031f1))
* **models:** read Arabic vowel signs with a model of their own ([#28](https://github.com/y3owk1n/yomi/issues/28)) ([1e0cbf2](https://github.com/y3owk1n/yomi/commit/1e0cbf2d4178e4c1c62cf03b4300a49b92533ba3))


### Bug Fixes

* end Arabic words in ى, not the Persian ی that looks the same ([#31](https://github.com/y3owk1n/yomi/issues/31)) ([51e1e98](https://github.com/y3owk1n/yomi/commit/51e1e9818bbbcfda88db569c338c6abbacdd6495))
* keep names in mixed case, such as Trade.Desk, in one piece ([#36](https://github.com/y3owk1n/yomi/issues/36)) ([661282f](https://github.com/y3owk1n/yomi/commit/661282f98bc8971181818afbb76818adc4ed62e5))
* **nn:** read a line one or two columns wide without crashing ([#46](https://github.com/y3owk1n/yomi/issues/46)) ([845bd1b](https://github.com/y3owk1n/yomi/commit/845bd1bc0196ec57e924d898a20c3b18340f388b))
* read a headword with smaller text close beside it ([#32](https://github.com/y3owk1n/yomi/issues/32)) ([d3cedef](https://github.com/y3owk1n/yomi/commit/d3cedef67007e025dc64837131d055cf8447e24d))
* read grey text and text dimmed behind a dialog ([#50](https://github.com/y3owk1n/yomi/issues/50)) ([9060742](https://github.com/y3owk1n/yomi/commit/9060742b3886d91207f432cb947c2a56b47839ad))
* read headwords beside smaller text in their own case ([#34](https://github.com/y3owk1n/yomi/issues/34)) ([e9f9253](https://github.com/y3owk1n/yomi/commit/e9f9253a05cf2e513555714bb48908d3af5394f1))
* read headwords of two words whole beside smaller text ([#39](https://github.com/y3owk1n/yomi/issues/39)) ([2b9a6be](https://github.com/y3owk1n/yomi/commit/2b9a6bef3a5be3d72e67e7756aff3f46d48c11f2))
* read labels in a tight border or on a tight fill ([#53](https://github.com/y3owk1n/yomi/issues/53)) ([dfa800c](https://github.com/y3owk1n/yomi/commit/dfa800c905c07ba0845f5b60b5faa4ffb41aaa77))
* read large headings and text beside photos ([#49](https://github.com/y3owk1n/yomi/issues/49)) ([6dd94d9](https://github.com/y3owk1n/yomi/commit/6dd94d91d28e1db6f8c521b80859e62d232f6032))
* read nothing in a region too narrow for text, not crash ([#37](https://github.com/y3owk1n/yomi/issues/37)) ([cb63cbd](https://github.com/y3owk1n/yomi/commit/cb63cbd95173d5a9bcbf7a997750ff0f0a663d42))
* read selected text ([#54](https://github.com/y3owk1n/yomi/issues/54)) ([ece26a2](https://github.com/y3owk1n/yomi/commit/ece26a2c6569f9df7787829a94ca552f09e86d3f))
* read struck-through text ([#52](https://github.com/y3owk1n/yomi/issues/52)) ([6519bd9](https://github.com/y3owk1n/yomi/commit/6519bd9973f2da002617b2f253d8ab9e5427b1a2))
* read underlined links in Chinese, Japanese and Korean ([#51](https://github.com/y3owk1n/yomi/issues/51)) ([94c93a9](https://github.com/y3owk1n/yomi/commit/94c93a933feffd0905f6fe673b742b91d5daa2ec))
* read words marked by a search ([#55](https://github.com/y3owk1n/yomi/issues/55)) ([309896e](https://github.com/y3owk1n/yomi/commit/309896e7a9bd4115659f3eb8d09e5c1367ce3745))
* refuse a model file whose parts do not fit together ([#45](https://github.com/y3owk1n/yomi/issues/45)) ([5ac8d54](https://github.com/y3owk1n/yomi/commit/5ac8d54e37cceca163e935f8062a757439b502d0))
* spell the Persian ending هٔ as Persian text does ([#30](https://github.com/y3owk1n/yomi/issues/30)) ([6782087](https://github.com/y3owk1n/yomi/commit/67820874be561f5b8a1791bd329dd89712065552))


### Performance Improvements

* hold one copy of each model's weights and leave less garbage ([#38](https://github.com/y3owk1n/yomi/issues/38)) ([d0bed89](https://github.com/y3owk1n/yomi/commit/d0bed89ac4f32df8bc8b00d569ed7638ac44cec6))
* **nn:** add all the weights of a depthwise row in one kernel call ([#47](https://github.com/y3owk1n/yomi/issues/47)) ([3faecc2](https://github.com/y3owk1n/yomi/commit/3faecc2b5261d70b5fcb6b1b96a9440c1bb28e5e))
* reuse the memory of a read's prepared lines ([#48](https://github.com/y3owk1n/yomi/issues/48)) ([6bc523f](https://github.com/y3owk1n/yomi/commit/6bc523f13858d28757246f2e4ce36d4bdd5b94e1))

## [0.1.2](https://github.com/y3owk1n/yomi/compare/v0.1.1...v0.1.2) (2026-12-24)


### Features

* **models:** find Burmese and Thai without loops in small windows ([#25](https://github.com/y3owk1n/yomi/issues/25)) ([cb6f7e4](https://github.com/y3owk1n/yomi/commit/cb6f7e45b49fe82d8ced6363f5c9038da5872b56))
* read Lao and Burmese better in the fonts macOS uses ([#24](https://github.com/y3owk1n/yomi/issues/24)) ([f685b4f](https://github.com/y3owk1n/yomi/commit/f685b4fba7d4347b297cceaf7de7db47de3e57cb))


### Bug Fixes

* **models:** skip icons beside labels ([#20](https://github.com/y3owk1n/yomi/issues/20)) ([a9c4c6f](https://github.com/y3owk1n/yomi/commit/a9c4c6f93dda1f2dc94f26b0d20f36bde3b59d48))
* read a headword beside its pronunciation ([#18](https://github.com/y3owk1n/yomi/issues/18)) ([398b2db](https://github.com/y3owk1n/yomi/commit/398b2db1560f837e831b329391317b01a5451c88))
* read bold headlines and keep words with wide letters whole ([#15](https://github.com/y3owk1n/yomi/issues/15)) ([7a74706](https://github.com/y3owk1n/yomi/commit/7a7470653d6db2118fe640b837149556d9373eb6))
* read headwords beside smaller text and more headlines ([#17](https://github.com/y3owk1n/yomi/issues/17)) ([f4446a4](https://github.com/y3owk1n/yomi/commit/f4446a404e25d8b5fe736ec42d2ba289ef89de2a))
* read rows that the window's edge cuts ([#19](https://github.com/y3owk1n/yomi/issues/19)) ([1989690](https://github.com/y3owk1n/yomi/commit/1989690fd633891627084386bb75a752e2a6c20b))
* read the footnote mark after a bold headline ([#22](https://github.com/y3owk1n/yomi/issues/22)) ([36c6f3a](https://github.com/y3owk1n/yomi/commit/36c6f3a14dc5ed7d0397a460c00da9c16ba8257e))


### Performance Improvements

* read a frame faster and with less memory ([#21](https://github.com/y3owk1n/yomi/issues/21)) ([e78fe3b](https://github.com/y3owk1n/yomi/commit/e78fe3b68008e9d9a9a24dc6268c1107302e5abc))

## [0.1.1](https://github.com/y3owk1n/yomi/compare/v0.1.0...v0.1.1) (2026-12-23)


### Features

* read dictionary pronunciations with an optional phonetic model ([#8](https://github.com/y3owk1n/yomi/issues/8)) ([9301607](https://github.com/y3owk1n/yomi/commit/9301607ba59670652d5dff3516c0bbbc48da9b65))


### Bug Fixes

* box characters where they are drawn and read the stop that ends a line ([#13](https://github.com/y3owk1n/yomi/issues/13)) ([1dda593](https://github.com/y3owk1n/yomi/commit/1dda593c57199c7f1797df0555c81c004dcb1bbe))
* read accented Latin on a CJK page with the Western model ([#6](https://github.com/y3owk1n/yomi/issues/6)) ([6fc8c7f](https://github.com/y3owk1n/yomi/commit/6fc8c7ffb6b09e0fb4b0c5fa6c62cd3f4780b63d))
* read Chinese, Japanese and Korean labels, dates and quotes correctly ([#9](https://github.com/y3owk1n/yomi/issues/9)) ([30061e9](https://github.com/y3owk1n/yomi/commit/30061e9d0d210e6100b90872220036d280885bc3))
* read coloured links on pictures and footnote marks ([#14](https://github.com/y3owk1n/yomi/issues/14)) ([3af27c8](https://github.com/y3owk1n/yomi/commit/3af27c82b246699d4a4e966e46bff510284a23cb))
* read large CJK headings and short Arabic, Persian and Hebrew labels correctly ([#10](https://github.com/y3owk1n/yomi/issues/10)) ([5e25bab](https://github.com/y3owk1n/yomi/commit/5e25bab9de63431f2487152fceac2dfdf857fc76))
* read short Arabic and Persian labels correctly and without Urdu letters ([#11](https://github.com/y3owk1n/yomi/issues/11)) ([d7142c3](https://github.com/y3owk1n/yomi/commit/d7142c3bd80922b7dcd4caccc12ebb2989c9c3d4))
* read small menus in their own script and Arabic, Persian and Urdu more accurately ([#12](https://github.com/y3owk1n/yomi/issues/12)) ([90d6c05](https://github.com/y3owk1n/yomi/commit/90d6c05e1d2b2f4b2e32f03bfb056f0322d374dd))

## 0.1.0 (2026-12-18)


### Features

* **cmd:** read screenshots from the command line ([64fd1c1](https://github.com/y3owk1n/yomi/commit/64fd1c16119ffe46a6c23de799b9504c9bf2d54e))
* **cmd:** read with a model loaded from a directory ([71250c7](https://github.com/y3owk1n/yomi/commit/71250c704f9da5befa474c93c634a79acb016605))
* **cmd:** read with the CJK model ([da633d0](https://github.com/y3owk1n/yomi/commit/da633d06c533e93bef6821fa8032b47458d1d62f))
* give every word its character boxes ([f4c2a39](https://github.com/y3owk1n/yomi/commit/f4c2a39d29b3853616eaef2a39f84cb1501f087e))
* **linefind:** find faint text on plain backgrounds ([cb90d0a](https://github.com/y3owk1n/yomi/commit/cb90d0ae3d8814f97f65d97ec853512d7eb476a3))
* **linefind:** find text lines in screen frames ([c182867](https://github.com/y3owk1n/yomi/commit/c182867bd511cced79dbfa5cffd058fa3bd23437))
* **models:** add the CJK recognizer ([e108dbd](https://github.com/y3owk1n/yomi/commit/e108dbdae067d8714baeaf8da42545981363e9b8))
* **models:** add the Indic recognizer and route to it ([3793bcf](https://github.com/y3owk1n/yomi/commit/3793bcf36cd3ebfa23dd7e14ddb53224a045feb9))
* **models:** add the Southeast Asian and Georgian, Armenian and Ethiopic recognizers ([ca57a0f](https://github.com/y3owk1n/yomi/commit/ca57a0f8b25725d4d9f38c3c3c542ba207f33d53))
* **models:** add the western recognizer ([ba81d48](https://github.com/y3owk1n/yomi/commit/ba81d48af8c77951520e485c24f097c6963dd4d0))
* **models:** fine-tune caucasian on rendered pages ([bab18e3](https://github.com/y3owk1n/yomi/commit/bab18e3b50fbdafbf2e6f94bfa467d6546e121f8))
* **models:** fine-tune cjk on curly quotes drawn the way macOS draws them ([fb58b59](https://github.com/y3owk1n/yomi/commit/fb58b593872ccce426249acc487180b357298936))
* **models:** fine-tune cjk on the Traditional Chinese faces of Taiwan and Hong Kong ([551749b](https://github.com/y3owk1n/yomi/commit/551749b3f070dd412ca9855a1970779e80bef212))
* **models:** fine-tune cjk with more CJK punctuation ([59d7ba6](https://github.com/y3owk1n/yomi/commit/59d7ba66b918bac419adbfc45a2c998b4530f075))
* **models:** fine-tune indic on Devanagari interface weights ([9d16dc0](https://github.com/y3owk1n/yomi/commit/9d16dc0ba300554d827e5e5f3a5f13ab3473d1e8))
* **models:** fine-tune indic on more rendered pages ([55d0b74](https://github.com/y3owk1n/yomi/commit/55d0b7401aa87aed06370d4ee17580346dcde971))
* **models:** fine-tune sea on rendered pages ([2cc4f12](https://github.com/y3owk1n/yomi/commit/2cc4f126f9e7a11ff2b47724de71b40b1357463d))
* **models:** fine-tune sea on Thai pages with display headlines ([4d399d8](https://github.com/y3owk1n/yomi/commit/4d399d8f50693a084e08ef805a58aac6ed56cee0))
* **models:** fine-tune the router on rendered pages ([7b32981](https://github.com/y3owk1n/yomi/commit/7b3298186d58f0f4d98eeae72cfee21855650a90))
* **models:** fine-tune western and cjk on rendered pages ([b11d27b](https://github.com/y3owk1n/yomi/commit/b11d27bfa9cea8e48194685d2561b6c5103a49ec))
* **models:** retrain CJK with each language's punctuation ([ac401b6](https://github.com/y3owk1n/yomi/commit/ac401b6561f480431682f8001959c032c4154d20))
* **models:** retrain western with controls, inverted marks and reweighted languages ([efec9d9](https://github.com/y3owk1n/yomi/commit/efec9d9b8ff4b6577f1cbe17c13347d66451cf89))
* **models:** widen the Indic recognizer for 5 points more Hindi ([d8d1de9](https://github.com/y3owk1n/yomi/commit/d8d1de98b87052e39a4870901f30fb7a88617ab2))
* **models:** widen the right-to-left recognizer ([cf64361](https://github.com/y3owk1n/yomi/commit/cf643614e4b21213e9310cce30a50e6332d4c65e))
* **nn:** load weights stored as half floats ([e5e671b](https://github.com/y3owk1n/yomi/commit/e5e671b838a1bb085d70cb486ce5c3363b4e856c))
* **nn:** name each model's family and a router's labels ([e4fc30d](https://github.com/y3owk1n/yomi/commit/e4fc30d671846db0c9976a7cc1da5db2f80d04dc))
* **nn:** run gated heads for large alphabets ([e8e651a](https://github.com/y3owk1n/yomi/commit/e8e651a066518ef6190a34a3751badeb0e8d681c))
* **nn:** run the recognizer network in pure Go ([9e4d826](https://github.com/y3owk1n/yomi/commit/9e4d826af15e9da81ed7d43924815996f2758a3e))
* **prep:** measure ink against the background under each pixel ([c3a4305](https://github.com/y3owk1n/yomi/commit/c3a4305dfb07c4da39b93b5ce540810b40bef268))
* **prep:** turn line crops into recognizer input ([828ddb8](https://github.com/y3owk1n/yomi/commit/828ddb8ded1ec2b9cc05b3b68ba9e6f8715f2192))
* read frames at fractional display scales ([0ed13fe](https://github.com/y3owk1n/yomi/commit/0ed13fe174705c9742883ce14e9976342af3c891))
* read right-to-left words in logical order, with an Arabic and Hebrew model ([818d181](https://github.com/y3owk1n/yomi/commit/818d1810ea6faebfb317c7c086e1d04a569b355e))
* read screen frames into lines of words ([e19feac](https://github.com/y3owk1n/yomi/commit/e19feac7df296bedba63ead99d4432d3cdb6277d))
* reread Latin in a CJK line with the Western model ([1815b9a](https://github.com/y3owk1n/yomi/commit/1815b9a68e3b7534db286fa9b78a47567437de1d))
* route each line to its script's recognizer ([b811eae](https://github.com/y3owk1n/yomi/commit/b811eaef28b6caf322ffbb285b2d2886c04bbd7a))
* **route:** read an unsure line with the page's main family too ([b66185a](https://github.com/y3owk1n/yomi/commit/b66185a1593b772f8eff7b19138a1ec7346f9ce9))
* settle lookalike letters on each word's script ([8dff92f](https://github.com/y3owk1n/yomi/commit/8dff92f2d900cbc4b012f82618b8a2b581fb7940))
* **train:** add a gated head for large alphabets ([e244540](https://github.com/y3owk1n/yomi/commit/e2445403cfcd2f72b2ce07fc284c96e3ad7eaac1))
* **train:** add an Urdu family set in Nastaliq for the rtl recognizer ([2822849](https://github.com/y3owk1n/yomi/commit/2822849423ebf84ae5ce802f86fdf2e2093c723c))
* **train:** add Indic, Southeast Asian, Georgian, Armenian and Ethiopic text and fonts ([24206d4](https://github.com/y3owk1n/yomi/commit/24206d4ab26889398d1eaae2bd3432026a8a06bf))
* **train:** add the CJK family ([96a07c9](https://github.com/y3owk1n/yomi/commit/96a07c9e3ccbcc4f66aa68477e938fcaf50bee68))
* **train:** add the right-to-left family ([24d5302](https://github.com/y3owk1n/yomi/commit/24d53029fb37f13445b152e2baf671002f76f6f3))
* **train:** add the western character set and multilingual text ([7ef4d9e](https://github.com/y3owk1n/yomi/commit/7ef4d9eced15666fb90fcac226e91a745ba2a627))
* **train:** an open evaluation set anyone can fetch and score ([26012b2](https://github.com/y3owk1n/yomi/commit/26012b239b8670d651975ab42f830568edb0c876))
* **train:** build evaluation pages from the Mac's UI strings ([bf7d236](https://github.com/y3owk1n/yomi/commit/bf7d236338134bbcd80195230f5da1adbe3203fa))
* **train:** draw a monospaced font's wide space in some shaped lines ([f48e54f](https://github.com/y3owk1n/yomi/commit/f48e54f8645e92213350f6544947c1ba24384d5a))
* **train:** draw form controls beside some training labels ([c4a6f8e](https://github.com/y3owk1n/yomi/commit/c4a6f8e840578020d8b0a023a9a26c5747096832))
* **train:** export gated heads with argmax reference crops ([76c7560](https://github.com/y3owk1n/yomi/commit/76c75608df9e6fe96fc4d8d833debbb943e16e47))
* **train:** fall back across fonts and render non-text crops ([b046e5c](https://github.com/y3owk1n/yomi/commit/b046e5c4b2562e1e4a9c775c20555eccd99dfd8f))
* **train:** fetch word lists from Wikipedia for languages wordfreq lacks ([81bb445](https://github.com/y3owk1n/yomi/commit/81bb445b19678690c13f641a19ca0c8da6f0b5ad))
* **train:** fine-tune from a checkpoint on old and new sets together ([50a211b](https://github.com/y3owk1n/yomi/commit/50a211b6f33c0e21ca46f64ee9db94926c82e6b9))
* **train:** fine-tune from the exported models, and a contributor guide ([3d3f826](https://github.com/y3owk1n/yomi/commit/3d3f826b641c47d9c2777694ff24a1ab917cda2c))
* **train:** fine-tune the router on several sets ([ad3e0f7](https://github.com/y3owk1n/yomi/commit/ad3e0f7029835876cc3b2095d2c924e9ce8cb448))
* **train:** keep pre-rendered sets on disk ([030980f](https://github.com/y3owk1n/yomi/commit/030980fb8e2a1f3d2c1c430826110ab865dcf6bf))
* **train:** open Spanish questions with inverted marks and weight Cyrillic and Vietnamese up ([d63c089](https://github.com/y3owk1n/yomi/commit/d63c0899b10e5c29ed1d4b1062f158d3b9f316e1))
* **train:** read at two columns a step for crowded scripts ([f4f527c](https://github.com/y3owk1n/yomi/commit/f4f527c28417e4674a304b7426dbc41c5ca6ed64))
* **train:** read eval pages with tesseract and Windows.Media.Ocr ([eb82724](https://github.com/y3owk1n/yomi/commit/eb8272445bb68f98e574e98cff6686a4bf4faa97))
* **train:** read evaluation pages with PaddleOCR ([720dbc4](https://github.com/y3owk1n/yomi/commit/720dbc4b5f558390a69fa07caf832b38eef114fe))
* **train:** render one line in seven at display size, mostly bold ([9934933](https://github.com/y3owk1n/yomi/commit/9934933b1ed654251ea422d4106561453c586b69))
* **train:** render pages in every script family ([2d5c547](https://github.com/y3owk1n/yomi/commit/2d5c5471ba04a59aca74c5556f1389861205250d))
* **train:** resume a run and read batches ahead ([43a4bc9](https://github.com/y3owk1n/yomi/commit/43a4bc9f2919502a0394ea10f5cb1d1bd732a54f))
* **train:** score characters for scripts written without spaces ([46c59e5](https://github.com/y3owk1n/yomi/commit/46c59e53714aedf14e7f58dbb1cf9f00ca702836))
* **train:** shape right-to-left and complex scripts ([5216183](https://github.com/y3owk1n/yomi/commit/5216183945de6afa1ef32bbeb48680586d9c078f))
* **train:** train a router over the script families ([7216309](https://github.com/y3owk1n/yomi/commit/7216309f3560727c15fd00a9840d59843695b3bf))
* **train:** train Georgian, Armenian and Ethiopic on monospace fonts ([d6b460f](https://github.com/y3owk1n/yomi/commit/d6b460f781ee7814787776dd4efcd306048ed15a))
* **train:** train on CUDA when it is there ([f8d06f5](https://github.com/y3owk1n/yomi/commit/f8d06f5ff71d8cb7a686b2d9d943e84914ccc899))
* **train:** train on four times each bucket's lines by default ([2855556](https://github.com/y3owk1n/yomi/commit/2855556a0f00ade165bd6551dc3a30e77d6d2662))
* **train:** train on rendered web-like pages and score on real sites ([0a796f3](https://github.com/y3owk1n/yomi/commit/0a796f3507dae81d11bf9b7c0c7aed1ef239d8db))
* **train:** train right-to-left on monospace Arabic and Hebrew ([67ad7f7](https://github.com/y3owk1n/yomi/commit/67ad7f73b31db869e9e5cbdf0c726bb00f2ff46e))
* **train:** widen the fonts for Indic, Southeast Asian and Caucasian scripts ([e82b801](https://github.com/y3owk1n/yomi/commit/e82b80165a15590039eaca92781a4838939d56ee))
* **train:** widen the Hebrew and Arabic fonts ([6be5021](https://github.com/y3owk1n/yomi/commit/6be502179f4740b5e27c4129942800d244ba9aa5))


### Bug Fixes

* blank the lines above and below in a line's crop ([b5fada2](https://github.com/y3owk1n/yomi/commit/b5fada2c18e7cc009a3e2adb3cc74b562a401367))
* break words at a gap of 0.75 line heights ([5cc45a7](https://github.com/y3owk1n/yomi/commit/5cc45a7a4d018f06cd48d5cc9d1280f0abb2bacd))
* break words at gaps wider than any space ([7be14cc](https://github.com/y3owk1n/yomi/commit/7be14ccd6dcc5c98c691cdacda88bf8f3f20a9e8))
* **cmd:** end the usage error without punctuation ([259a3ce](https://github.com/y3owk1n/yomi/commit/259a3ce77fcd54296f2bd0525258836a5c50b200))
* drop lone characters read with low confidence ([20f20ff](https://github.com/y3owk1n/yomi/commit/20f20ffab0a710a4555f9fd378000231b5d55342))
* drop round icons a routed read gives as 〇 ([285036c](https://github.com/y3owk1n/yomi/commit/285036c78f671f5b990323a9236de8deb2e37f03))
* drop spaces at the ends of a Latin reread in a CJK line ([8005bef](https://github.com/y3owk1n/yomi/commit/8005bef25cb634978b312427f8ee67ca8866d440))
* fit word and character boxes to the line's ink ([64db4a0](https://github.com/y3owk1n/yomi/commit/64db4a0fbc0c65c20a8acd5caad4f1865c85722b))
* hand a line read as mostly ASCII back to the base recognizer ([eb229dc](https://github.com/y3owk1n/yomi/commit/eb229dc2a5f2b3220eb22b47ce783ed7dc0d82e3))
* keep a CJK read that holds CJK over a Western reread ([0541a0c](https://github.com/y3owk1n/yomi/commit/0541a0c07f86f2302505ee9b2ca8670d86247ab9))
* **linefind:** count a large word's own pieces as part of it, not as rows ([a398806](https://github.com/y3owk1n/yomi/commit/a39880651a12bb7df517b6ae5bea754599321d7a))
* **linefind:** cut apart rows of text that touch ([580eb02](https://github.com/y3owk1n/yomi/commit/580eb0274bbcbca7ce1b8997f6fcb6cef1994d95))
* **linefind:** cut touching rows that are one glyph wide ([bcc075a](https://github.com/y3owk1n/yomi/commit/bcc075ac65f390f185c1867bdedda19628ef40f4))
* **linefind:** drop an icon at the start of a line ([a1d9ca7](https://github.com/y3owk1n/yomi/commit/a1d9ca71cc47f913d8de97b58370c5fe5fe88cb7))
* **linefind:** find a fused line's stacked rows again with it ([736fc1c](https://github.com/y3owk1n/yomi/commit/736fc1cf662aa7a1e5f12b15582c7143955168bd))
* **linefind:** find a fused row of bold Thai again with strokes as ink ([b3ca519](https://github.com/y3owk1n/yomi/commit/b3ca519abd417702495b918d5ae2e9698da3da96))
* **linefind:** group blobs fused across rows after the rest ([2a376a4](https://github.com/y3owk1n/yomi/commit/2a376a4676ce1a44a13448c38b881a7dbfd12d6f))
* **linefind:** judge a faint line's ring without the text around it ([05a5354](https://github.com/y3owk1n/yomi/commit/05a53548cff4764522c00166c3b7a882b4461100))
* **linefind:** keep fragments beside a line out of its baseline vote ([611503a](https://github.com/y3owk1n/yomi/commit/611503a782cc07925889756ca6d06d4edba503a4))
* **linefind:** keep large bold headings in one line ([17ad8dd](https://github.com/y3owk1n/yomi/commit/17ad8dd34e959cc3207993d76c7dcae6db766a58))
* **linefind:** keep large bold lowercase from taking the page's cap height ([28a8d61](https://github.com/y3owk1n/yomi/commit/28a8d6108779947d56004a41c50698439d6b1925))
* **linefind:** keep large type whole: bold stems, split headings and glyph pieces ([d975e6c](https://github.com/y3owk1n/yomi/commit/d975e6ccafae3b5734d3bb46b70daa9c0720e956))
* **linefind:** keep tightly set Thai rows apart ([09b71ed](https://github.com/y3owk1n/yomi/commit/09b71ed2f8639900aadf4c82875ca1dc10f6d680))
* **linefind:** keep two tight rows of glyphs apart when merging stacks ([bbc2107](https://github.com/y3owk1n/yomi/commit/bbc21078416b4d091150f2662a79b0eca24cf4c3))
* **linefind:** keep wide strokes, large figures and their commas whole ([fa38d81](https://github.com/y3owk1n/yomi/commit/fa38d81446d9028b51489f4a1e287b4eb4083d9f))
* **linefind:** read large CJK headings as whole lines ([0084f84](https://github.com/y3owk1n/yomi/commit/0084f841ad8a79757601d6778284dbb63f6d8fd1))
* **linefind:** read stacked CJK glyphs as one line ([574cb1c](https://github.com/y3owk1n/yomi/commit/574cb1ce3956e83ad7a5ec102c799d6e4c2882c9))
* **linefind:** rejoin glyphs cut at an e's crossbar ([f282f82](https://github.com/y3owk1n/yomi/commit/f282f82d6c68b33a2a2111e701d678b904ad5f6a))
* **prep:** erase link underlines that sit on the bottom quarter's edge ([b6bce44](https://github.com/y3owk1n/yomi/commit/b6bce44ac1f26b0f4e8165ca3429d96030f68da7))
* **prep:** erase underlines below the baseline so linked words keep their spaces ([2c2bfdb](https://github.com/y3owk1n/yomi/commit/2c2bfdba0142ed90202cce35d1939ddfd8231ebc))
* **prep:** find a gradient background under solid text ([e028405](https://github.com/y3owk1n/yomi/commit/e028405ab63460d9fe3cb9263a49fc138366523a))
* **prep:** keep a resampled frame's ringing out of the line's background ([f2f0620](https://github.com/y3owk1n/yomi/commit/f2f0620f64a2aba9b03e96fb621c707dd7269f5e))
* **prep:** take a crop's background from its commonest luma, not its border ([5024b8c](https://github.com/y3owk1n/yomi/commit/5024b8cc41e59856aad6e5eb19f5091cb32536de))
* read a lone Chinese label on an English page ([b6d8e8c](https://github.com/y3owk1n/yomi/commit/b6d8e8c9902815763f9ea30a60f4f22bb5d22211))
* read short Chinese labels from a Han crop ([0fcce68](https://github.com/y3owk1n/yomi/commit/0fcce686ecbe90d353382dbaa328c9cbcb975909))
* **route:** read short Chinese labels the router gives another family ([aa1b4a5](https://github.com/y3owk1n/yomi/commit/aa1b4a54a7e484b658b3fc705239efbb2ef4935f))
* settle yeh and kaf on the page's language from its word endings ([101466d](https://github.com/y3owk1n/yomi/commit/101466dbc43ae8627d704b37d80fb353cfa6370f))
* **train:** back off when Wikipedia rate-limits the word fetch ([d5cd3e3](https://github.com/y3owk1n/yomi/commit/d5cd3e322324e4f5dda66e18d8d7fe06b7215e1b))
* **train:** cap the font cache at 40 faces and draw from fewer weights ([bec2062](https://github.com/y3owk1n/yomi/commit/bec206271aeafebe9906ec1013f04d6bac3c812d))
* **train:** compute CTC on the batch's columns with an exact gradient ([68ad0b1](https://github.com/y3owk1n/yomi/commit/68ad0b1498bb15cf45a04fed1bf8ff80ee418aae))
* **train:** count a wrapped token in a page's answer key line by line ([bdd289d](https://github.com/y3owk1n/yomi/commit/bdd289de133d2afcba70b9057886ebd6cf3895a5))
* **train:** end Hindi, Marathi, Nepali, Bengali and Punjabi sentences with a danda ([ddf314f](https://github.com/y3owk1n/yomi/commit/ddf314f35c553ea04328365ef1c535499cc6386f))
* **train:** export ft-eval checkpoints under their own family ([96d99e6](https://github.com/y3owk1n/yomi/commit/96d99e6a8e4dba1427bfd715ea8d1610cde9ab33))
* **train:** give each CJK language its own punctuation ([8b39165](https://github.com/y3owk1n/yomi/commit/8b39165bfda2776f77bf7bb03d49148ea3a5f780))
* **train:** keep pre-render memory bounded ([cdc07d0](https://github.com/y3owk1n/yomi/commit/cdc07d07b5f3251147ca382e8e889094d8b17cce))
* **train:** label router lines by the alphabet that covers them ([bdfe209](https://github.com/y3owk1n/yomi/commit/bdfe209c820579f872dccc649a88ec704f432890))
* **train:** match prep.py's underline erasing to the Go rule ([a245675](https://github.com/y3owk1n/yomi/commit/a245675cdd6dbc8afa9fd7e3537a97c4961027a5))
* **train:** render shaped lines only in fonts that cover every character ([40bce45](https://github.com/y3owk1n/yomi/commit/40bce45012f89aefcd13b18dfce2c3e182e8e5ff))
* **train:** score CJK and Thai characters at the box they sit in ([d76f11a](https://github.com/y3owk1n/yomi/commit/d76f11a93da752145c25c605a4cc7d3800989787))


### Performance Improvements

* **linefind:** skip background rows and read the frame in memory order ([884855d](https://github.com/y3owk1n/yomi/commit/884855da62e6acb21853150aab46585a853465bf))
* **models:** ship every model's weights as half floats ([732eb87](https://github.com/y3owk1n/yomi/commit/732eb87a590b62e83f89c2f489005f27d63b970f))
* **nn:** end each pointwise layer on an overlapping vector run, not a scalar tail ([7dc8b08](https://github.com/y3owk1n/yomi/commit/7dc8b08b0a3951a0cd5d6446eb598f010d52b50c))
* **nn:** finish the gated head's sums and bias in the arm64 kernel ([e8f72df](https://github.com/y3owk1n/yomi/commit/e8f72dfab0de991e26064a80730569a902b42777))
* **nn:** finish the gated head's sums and bias in the AVX2 kernel ([0064030](https://github.com/y3owk1n/yomi/commit/00640307a1f2c0e4500750626f7ebd1cf2365674))
* **nn:** give amd64 a character tile that fits its vector registers ([0668ab0](https://github.com/y3owk1n/yomi/commit/0668ab010fce86fc1324b9e48d3d156cae2cb4ed))
* **nn:** give amd64 a pointwise tile that fits its vector registers ([88672af](https://github.com/y3owk1n/yomi/commit/88672af386db6ce73319746a4c43fcaac4a66741))
* **nn:** run a short last tile in the vector kernel and read steps without a transposed copy ([98085be](https://github.com/y3owk1n/yomi/commit/98085bec13b7e5a7c7b40e05f675bc43fb2c700c))
* **nn:** run pointwise layers sixteen positions at a time, blocked across tiles ([9548b41](https://github.com/y3owk1n/yomi/commit/9548b411388dfbf9c78ecff014d251e5663e7da4))
* **nn:** run the gated projection through the pointwise kernel ([230cb99](https://github.com/y3owk1n/yomi/commit/230cb99934c7110d4e7dff2b677fa40cac1c177a))
* **nn:** run the hot kernels in AVX2 on amd64 ([5d1e3f8](https://github.com/y3owk1n/yomi/commit/5d1e3f8f8fc861daf894f4075b781f27bb982ed6))
* **nn:** run the hot kernels in NEON on arm64 and trim scalar waste ([e293e9a](https://github.com/y3owk1n/yomi/commit/e293e9aa914dee8b61ece4050bc82f89c635b5b7))
* **nn:** tile the gated character head and skip negligible softmax terms ([d32f062](https://github.com/y3owk1n/yomi/commit/d32f06264404a665a873bfa997c845f8d360a980))
* **nn:** vectorize depthwise row tails and stride-2 taps ([a47aa3e](https://github.com/y3owk1n/yomi/commit/a47aa3e6ef0f52a1394c0e2ab417e35cfd6dbac8))
* **prep:** keep a crop's luma in bytes and its range from the histogram ([410bf86](https://github.com/y3owk1n/yomi/commit/410bf86b7505afffd50078d6bb5f553546d8184e))
* read each line only with the scripts its page is written in ([ce6cb07](https://github.com/y3owk1n/yomi/commit/ce6cb07ed494b3b50e0780c5acecec5a9ff37043))
* **train:** build the CJK word lists and character sets once ([a3cadb8](https://github.com/y3owk1n/yomi/commit/a3cadb8c6128a03554a0ac5f637a22d8582f507d))
* **train:** store pre-rendered lines contiguously ([28ee0d9](https://github.com/y3owk1n/yomi/commit/28ee0d976dd8e8eff2da68318a1311f61617322d))
