# Changelog

## [1.20.3](https://github.com/aceonline-tools/supcua-v2/compare/v1.20.2...v1.20.3) (2026-12-31)


### Bug Fixes

* keep the app reachable when the tray icon is lost or it is launched again ([#121](https://github.com/aceonline-tools/supcua-v2/issues/121)) ([c38f92b](https://github.com/aceonline-tools/supcua-v2/commit/c38f92b48fe5a63e87390cbeae97ae34077d31a8))

## [1.20.2](https://github.com/aceonline-tools/supcua-v2/compare/v1.20.1...v1.20.2) (2026-12-26)


### Bug Fixes

* leave Ctrl up when the keyboard hook does not see it ([#119](https://github.com/aceonline-tools/supcua-v2/issues/119)) ([26745f2](https://github.com/aceonline-tools/supcua-v2/commit/26745f2e3f772cc8593fa1e03c8281ca7d94e6f8))

## [1.20.1](https://github.com/aceonline-tools/supcua-v2/compare/v1.20.0...v1.20.1) (2026-12-26)


### Bug Fixes

* fire each hotkey press once and never leave Ctrl stuck ([#116](https://github.com/aceonline-tools/supcua-v2/issues/116)) ([1e78800](https://github.com/aceonline-tools/supcua-v2/commit/1e7880046b31a9a298e36bffa247a45167d2ca25))

## [1.20.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.19.1...v1.20.0) (2026-12-26)


### Features

* start modifier+key hotkeys on key-down while the modifier is held ([#114](https://github.com/aceonline-tools/supcua-v2/issues/114)) ([5bacf7d](https://github.com/aceonline-tools/supcua-v2/commit/5bacf7d3f3375ef9dcad76ce1c7526e277256131))

## [1.19.1](https://github.com/aceonline-tools/supcua-v2/compare/v1.19.0...v1.19.1) (2026-12-17)


### Bug Fixes

* single-key hotkeys start once on press and ignore auto-repeat ([#112](https://github.com/aceonline-tools/supcua-v2/issues/112)) ([2e5768d](https://github.com/aceonline-tools/supcua-v2/commit/2e5768d1078eb7b10a74e2eff70892951be53e77))

## [1.19.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.18.0...v1.19.0) (2026-12-14)


### Features

* keep auto-active from re-enabling the runner after a manual off ([#109](https://github.com/aceonline-tools/supcua-v2/issues/109)) ([12e52b6](https://github.com/aceonline-tools/supcua-v2/commit/12e52b6c45a6e60c38e4e699eb6bc5cd82750e88))

## [1.18.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.17.1...v1.18.0) (2026-12-11)


### Features

* modifier-only hotkeys (e.g. Ctrl+Shift) that fire on release ([#107](https://github.com/aceonline-tools/supcua-v2/issues/107)) ([b1db608](https://github.com/aceonline-tools/supcua-v2/commit/b1db6085ef777d8371eae0994c8269d8eba824c0))

## [1.17.1](https://github.com/aceonline-tools/supcua-v2/compare/v1.17.0...v1.17.1) (2026-12-11)


### Bug Fixes

* **settings:** tidy hotkey rows — helper and advisory text under the label, combo hint only when empty ([#105](https://github.com/aceonline-tools/supcua-v2/issues/105)) ([ea8c0cf](https://github.com/aceonline-tools/supcua-v2/commit/ea8c0cf07c7d8c50ca403d616745ff3f57a9c86b))

## [1.17.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.16.1...v1.17.0) (2026-12-11)


### Features

* combo global hotkeys (Ctrl/Alt/Shift/Win + key) with conflict reporting and modifier-release guard ([#103](https://github.com/aceonline-tools/supcua-v2/issues/103)) ([0774a7c](https://github.com/aceonline-tools/supcua-v2/commit/0774a7cd61e42ad4e46d802c3110fcab29a74bce))

## [1.16.1](https://github.com/aceonline-tools/supcua-v2/compare/v1.16.0...v1.16.1) (2026-12-07)


### Bug Fixes

* let inline action values use the available row width ([#99](https://github.com/aceonline-tools/supcua-v2/issues/99)) ([56c3877](https://github.com/aceonline-tools/supcua-v2/commit/56c387761cd756b6efe621aeb1687ba85210a430))

## [1.16.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.15.0...v1.16.0) (2026-12-07)


### Features

* group the Mouse add-action menu by button ([#97](https://github.com/aceonline-tools/supcua-v2/issues/97)) ([8adb52b](https://github.com/aceonline-tools/supcua-v2/commit/8adb52bc5da397ef439e4fcd278c66c37a1269fb))

## [1.15.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.14.2...v1.15.0) (2026-12-07)


### Features

* Script action that runs another saved script in place ([#95](https://github.com/aceonline-tools/supcua-v2/issues/95)) ([c977fe5](https://github.com/aceonline-tools/supcua-v2/commit/c977fe516fb6b949bb1a606a3a3f2c023ae3497d))

## [1.14.2](https://github.com/aceonline-tools/supcua-v2/compare/v1.14.1...v1.14.2) (2026-12-07)


### Bug Fixes

* stable inline action editing and no input focus after adding a mouse move ([#93](https://github.com/aceonline-tools/supcua-v2/issues/93)) ([a3c5620](https://github.com/aceonline-tools/supcua-v2/commit/a3c5620043a3765429092a8fc4cd77a334e7fd36))

## [1.14.1](https://github.com/aceonline-tools/supcua-v2/compare/v1.14.0...v1.14.1) (2026-12-07)


### Bug Fixes

* widen the capture idle-timer margins in TestCaptureLateTimerAndSerializedBackend ([#92](https://github.com/aceonline-tools/supcua-v2/issues/92)) ([e10f2db](https://github.com/aceonline-tools/supcua-v2/commit/e10f2db698dad24f5e59eaa74d8de303ef84daf5))


### Performance

* open the script editor instantly from a pre-warmed window ([#90](https://github.com/aceonline-tools/supcua-v2/issues/90)) ([674e989](https://github.com/aceonline-tools/supcua-v2/commit/674e989fe86ef3613d59477b4edfe97971b901af))

## [1.14.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.13.0...v1.14.0) (2026-12-07)


### Features

* hide the main window while the script editor is open ([#86](https://github.com/aceonline-tools/supcua-v2/issues/86)) ([e843d0e](https://github.com/aceonline-tools/supcua-v2/commit/e843d0e7b63e1eb2298da94f100887b12e0a778d))

## [1.13.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.12.3...v1.13.0) (2026-12-05)


### Features

* configurable delay between queued scripts ([#84](https://github.com/aceonline-tools/supcua-v2/issues/84)) ([758d1f3](https://github.com/aceonline-tools/supcua-v2/commit/758d1f385cf5cbd457215d98978eae48ba6b85f3))
* configurable overlay disabled style with idle and disabled state icons ([#83](https://github.com/aceonline-tools/supcua-v2/issues/83)) ([6f5a4fb](https://github.com/aceonline-tools/supcua-v2/commit/6f5a4fb0f3bf43aae5d70225631b85747668535a))

## [1.12.3](https://github.com/aceonline-tools/supcua-v2/compare/v1.12.2...v1.12.3) (2026-12-04)


### Bug Fixes

* **build:** ship a plain (non-garbled) release exe with full VERSIONINFO ([#81](https://github.com/aceonline-tools/supcua-v2/issues/81)) ([33758f5](https://github.com/aceonline-tools/supcua-v2/commit/33758f54399b234365fdb41ffb4bfb6b9bd97bc5))

## [1.12.2](https://github.com/aceonline-tools/supcua-v2/compare/v1.12.1...v1.12.2) (2026-12-04)


### Bug Fixes

* sweep the overlay progress ring smoothly on fast scripts ([9fcc959](https://github.com/aceonline-tools/supcua-v2/commit/9fcc9593c88c29ba5e28ae3cc5674094679e6890))

## [1.12.1](https://github.com/aceonline-tools/supcua-v2/compare/v1.12.0...v1.12.1) (2026-12-04)


### Bug Fixes

* an empty overlay text field shows no text ([639dd31](https://github.com/aceonline-tools/supcua-v2/commit/639dd31465b78284a5f7696e4d6868a2ffd9c479))
* drop the overlay spinner centre dot and align keycaps with the Lấy button ([ee1bbbb](https://github.com/aceonline-tools/supcua-v2/commit/ee1bbbb048c043140612a82438299db1324acfad))
* keep a 0 ms between-keys delay instead of falling back to the default ([e989c13](https://github.com/aceonline-tools/supcua-v2/commit/e989c138a9012dbe83edb8789be6830066e5545e))

## [1.12.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.11.0...v1.12.0) (2026-12-04)


### Features

* keycaps, admin status and editor polish ([e615468](https://github.com/aceonline-tools/supcua-v2/commit/e61546825b2f4995d5604e87bcc38bdf85f8089f))
* per-state overlay text and colours, running script name and progress ([7868ca9](https://github.com/aceonline-tools/supcua-v2/commit/7868ca90a01b6e4701d4d933053c0bf2fb64f0d2))


### Bug Fixes

* remember the last wait and delay values in the script editor ([c621b89](https://github.com/aceonline-tools/supcua-v2/commit/c621b899abd2bd4c56da042fede301d08464e8a4))

## [1.11.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.10.1...v1.11.0) (2026-12-02)


### Features

* list-first script editor with inline editing and grouped add menus ([#69](https://github.com/aceonline-tools/supcua-v2/issues/69)) ([17d5c9a](https://github.com/aceonline-tools/supcua-v2/commit/17d5c9aa6f0311e5c8343805655d99a8eb950656))

## [1.10.1](https://github.com/aceonline-tools/supcua-v2/compare/v1.10.0...v1.10.1) (2026-11-30)


### Bug Fixes

* two-column editor, main-window blur, Vietnamese default and UI polish ([#67](https://github.com/aceonline-tools/supcua-v2/issues/67)) ([6e7e092](https://github.com/aceonline-tools/supcua-v2/commit/6e7e092834c02cf9e2545c67387ea4d05db64807))

## [1.10.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.9.0...v1.10.0) (2026-11-30)


### Features

* Vietnamese UI with live language switching ([#51](https://github.com/aceonline-tools/supcua-v2/issues/51)) ([0fceb59](https://github.com/aceonline-tools/supcua-v2/commit/0fceb596f4cde418a2c78ecbc82b65f98579d10b))


### Bug Fixes

* balance editor cards and preserve labels in a fixed window ([#55](https://github.com/aceonline-tools/supcua-v2/issues/55)) ([fb8282e](https://github.com/aceonline-tools/supcua-v2/commit/fb8282ed1bf97aef939e08adb936d8da7ee856c4))
* save Separate-mode hotkeys with navigation keys and show why a save failed ([321586e](https://github.com/aceonline-tools/supcua-v2/commit/321586e490d6a00013fa3481f1e905318541bfe5))

## [1.9.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.8.1...v1.9.0) (2026-11-30)


### Features

* pick the auto-active process from running windows ([593c088](https://github.com/aceonline-tools/supcua-v2/commit/593c08878d03dcd142a673e10d283104821af2ee))


### Bug Fixes

* open the editor window without the 5 s stall ([0c648d3](https://github.com/aceonline-tools/supcua-v2/commit/0c648d39d6d9c43bf6f4308f333ecf684c0349b0))

## [1.8.1](https://github.com/aceonline-tools/supcua-v2/compare/v1.8.0...v1.8.1) (2026-11-28)


### Bug Fixes

* the overlay reacts to RCtrl on key-down ([e563223](https://github.com/aceonline-tools/supcua-v2/commit/e56322359b13e52e4923f64f6531c1fcb7134c6f))

## [1.8.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.7.1...v1.8.0) (2026-11-28)


### Features

* check for updates from Settings ([df3b7ba](https://github.com/aceonline-tools/supcua-v2/commit/df3b7ba21b6d0b0aa75fa145f6e5b377ef7e09f6))

## [1.7.1](https://github.com/aceonline-tools/supcua-v2/compare/v1.7.0...v1.7.1) (2026-11-28)


### Bug Fixes

* the status overlay shows the current state again (running, disabled, idle) ([1184da7](https://github.com/aceonline-tools/supcua-v2/commit/1184da77d9ac6617638abc474ccf758cae50dc07))

## [1.7.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.6.0...v1.7.0) (2026-11-28)


### Features

* record hotkeys in Settings with a Capture button ([faed4bf](https://github.com/aceonline-tools/supcua-v2/commit/faed4bf7fd4344287405652b5490692d4170d1f7))

## [1.6.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.5.2...v1.6.0) (2026-11-27)


### Features

* open the script editor in its own window (v1.6.0) ([d09ef4b](https://github.com/aceonline-tools/supcua-v2/commit/d09ef4bd626bc7bcaff71eefec3eb71f1291a06e))

## [1.5.2](https://github.com/aceonline-tools/supcua-v2/compare/v1.5.1...v1.5.2) (2026-11-27)


### Bug Fixes

* log overlay status changes and drawing errors ([2d24d8d](https://github.com/aceonline-tools/supcua-v2/commit/2d24d8d578a1a65a7a2557cbf9883acd8adfefaa))

## [1.5.1](https://github.com/aceonline-tools/supcua-v2/compare/v1.5.0...v1.5.1) (2026-11-27)


### Bug Fixes

* bold only for titles, aligned icon columns and no layout jumps ([dc40da1](https://github.com/aceonline-tools/supcua-v2/commit/dc40da1f92f06afca827ff1d216e5c10dfca73c1))
* load the UI about 2s faster by not using an mDNS host name ([d0a7413](https://github.com/aceonline-tools/supcua-v2/commit/d0a741352f8ff94dce7497c80c70a86568a354df))

## [1.5.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.4.1...v1.5.0) (2026-11-27)


### Features

* overlay style, button icons, key sequences and startup loader ([a22dfa5](https://github.com/aceonline-tools/supcua-v2/commit/a22dfa5590e0832f360ee8d815d526cabf08c0f0))

## [1.4.1](https://github.com/aceonline-tools/supcua-v2/compare/v1.4.0...v1.4.1) (2026-11-27)


### Bug Fixes

* show the licence screen on unlicensed machines ([1d531dc](https://github.com/aceonline-tools/supcua-v2/commit/1d531dc58ceb14154697d5fc6dc0e679ec105271))

## [1.4.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.3.0...v1.4.0) (2026-11-26)


### Features

* editor drag-and-drop reorder, insertion caret and group combobox ([f450c67](https://github.com/aceonline-tools/supcua-v2/commit/f450c678db73cc563ffc9971278a2dc335aeedcb))


### Bug Fixes

* remove the tree connector before script names in the Scripts list ([3373fac](https://github.com/aceonline-tools/supcua-v2/commit/3373fac45a19ebb77319ae907949faa81fe2fe4c))

## [1.3.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.2.3...v1.3.0) (2026-11-26)


### Features

* collapsible sidebar and a taller default window so all scripts fit without scrolling ([#15](https://github.com/aceonline-tools/supcua-v2/issues/15)) ([5abc707](https://github.com/aceonline-tools/supcua-v2/commit/5abc707867474da03e3321a956869551a69dc85d))

## [1.2.3](https://github.com/aceonline-tools/supcua-v2/compare/v1.2.2...v1.2.3) (2026-11-26)


### Bug Fixes

* scale the default window and minimum size by the monitor DPI ([c37f3de](https://github.com/aceonline-tools/supcua-v2/commit/c37f3de2c6905ce770df91bb97b3b9b96fea83ee))

## [1.2.2](https://github.com/aceonline-tools/supcua-v2/compare/v1.2.1...v1.2.2) (2026-11-25)


### Bug Fixes

* re-assert WebView2 controller visibility and bounds when the host window is shown ([#11](https://github.com/aceonline-tools/supcua-v2/issues/11)) ([ec20cbb](https://github.com/aceonline-tools/supcua-v2/commit/ec20cbb5a4654dff236e1b2aa7adc12c31c24d15))

## [1.2.1](https://github.com/aceonline-tools/supcua-v2/compare/v1.2.0...v1.2.1) (2026-11-25)


### Bug Fixes

* never leave a silent blank window at startup; production-path CI gate ([#9](https://github.com/aceonline-tools/supcua-v2/issues/9)) ([27c0432](https://github.com/aceonline-tools/supcua-v2/commit/27c043289ba376bcab13891d45882eea77a5ea1b))

## [1.2.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.1.0...v1.2.0) (2026-11-25)


### Features

* **ui:** replace Win32 UI with WebView2 + Svelte frontend ([#7](https://github.com/aceonline-tools/supcua-v2/issues/7)) ([84a8844](https://github.com/aceonline-tools/supcua-v2/commit/84a88449a9b3cd55b3071c613b0818a4215f2c1f))

## [1.1.0](https://github.com/aceonline-tools/supcua-v2/compare/v1.0.28...v1.1.0) (2026-11-16)


### Features

* clone script and auto-active toggle for game focus ([2aad148](https://github.com/aceonline-tools/supcua-v2/commit/2aad1484ddc2ee76aa994e43ce89a15dd255eb48))
* **updater:** check GitHub Releases instead of MinIO ([d6e008f](https://github.com/aceonline-tools/supcua-v2/commit/d6e008ff51e19c9e73cd6109f911493a0bd3f4dc))


### Bug Fixes

* memory and resource leaks found in v1.0.28 audit ([563270d](https://github.com/aceonline-tools/supcua-v2/commit/563270d00cf23514a4a073ee7504113586b65d83))
