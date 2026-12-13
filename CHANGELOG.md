# Changelog

All notable changes to Telark are documented here.

## [0.3.0](https://github.com/telark/telark/compare/v0.2.3...v0.3.0) - 2026-12-13

### ✨ Features

- Add the telark CLI with version, check, install, upgrade and auth ([#116](https://github.com/telark/telark/pull/116)) ([26e8b1e](https://github.com/telark/telark/commit/26e8b1eb0c7c4efe9a676f89d12454803ce390f9))
- Sign in to Valkey as the service's user, over TLS when set ([#116](https://github.com/telark/telark/pull/116)) ([602c3c9](https://github.com/telark/telark/commit/602c3c9b49bea38189c541e537c3d5619b3ddd42))
- Sign in to Valkey as its own user, over TLS when set ([#116](https://github.com/telark/telark/pull/116)) ([5daf322](https://github.com/telark/telark/commit/5daf322d0e593e1f2717460c60b31b8a6c2f8f1b))
- Ship copy-keys to copy the Redis keys into Valkey ([#116](https://github.com/telark/telark/pull/116)) ([2e2e37c](https://github.com/telark/telark/commit/2e2e37c4b55bee5ad06a98f6753157d3a46d0b21))
- Carry values over and copy the Redis keys on upgrade ([#116](https://github.com/telark/telark/pull/116)) ([5136a2e](https://github.com/telark/telark/commit/5136a2eee412034a44c33903336be6b08bb469de))
- Add a theme switch to the header ([#116](https://github.com/telark/telark/pull/116)) ([5947c27](https://github.com/telark/telark/commit/5947c278c6fe3ebd69ba933940f7bab9f9d89786))
- Tag Categories as new in the sidebar ([#116](https://github.com/telark/telark/pull/116)) ([a7dc2e1](https://github.com/telark/telark/commit/a7dc2e1ba22a07593154d6f49080814fb28dd8ac))
- Confirm a new bootstrap passkey with one the account has ([#116](https://github.com/telark/telark/pull/116)) ([8a539ac](https://github.com/telark/telark/commit/8a539ac39a81183cdaa061952aa8ab5a14cedcec))
- Add telark auth reset and telark insights ([#116](https://github.com/telark/telark/pull/116)) ([c90f250](https://github.com/telark/telark/commit/c90f250316caeb272c050e2e55af2e4fa0e6ee01))
- Add the image inventory and the model catalog, and harden auth ([#116](https://github.com/telark/telark/pull/116)) ([ee8f3b2](https://github.com/telark/telark/commit/ee8f3b2a4e1b78152f31933dae1a6c9bab8f931c))
- Add the Images pages and the model picker, and fit list tables ([#116](https://github.com/telark/telark/pull/116)) ([c85a04d](https://github.com/telark/telark/commit/c85a04d50d071ec36b9f4d553b54ba0443906f76))
- Compare version usage and read registries through a separate reader ([#116](https://github.com/telark/telark/pull/116)) ([5bc6b06](https://github.com/telark/telark/commit/5bc6b0621863a3f1516bd80169fa8485fc863d0d))
- Rebuild the Images pages with Compare, Inspect and registry access ([#116](https://github.com/telark/telark/pull/116)) ([1a6fffc](https://github.com/telark/telark/commit/1a6fffce61ea599f5a87723a482f72a3df428085))
- Rename Images to Inventory and add it to Home ([#116](https://github.com/telark/telark/pull/116)) ([2f2775a](https://github.com/telark/telark/commit/2f2775a276f187b71101c30b03d66d6f8663012c))
- Flag image version regressions from discovery's usage rollups ([#116](https://github.com/telark/telark/pull/116)) ([c4d79fd](https://github.com/telark/telark/commit/c4d79fdec26f1652ebf913750f20bfb228295276))

### 🐛 Bug Fixes

- Clear the SonarCloud findings ([#116](https://github.com/telark/telark/pull/116)) ([b8160c9](https://github.com/telark/telark/commit/b8160c9aa5f9c720b2b69570922e756c730566bd))
- Clear the image's critical and high vulnerabilities ([#116](https://github.com/telark/telark/pull/116)) ([43b20ad](https://github.com/telark/telark/commit/43b20adc38063f94df81629857440c1014afe08c))
- Cancel cleanly on Ctrl-C ([#116](https://github.com/telark/telark/pull/116)) ([2b84c0e](https://github.com/telark/telark/commit/2b84c0e49e5764f37976f08af3ab0fc8f495a3e7))
- Run Telark in the namespace it is installed in ([#116](https://github.com/telark/telark/pull/116)) ([680365c](https://github.com/telark/telark/commit/680365cd982c3183abb388873343ba98ddb8fdb4))
- Refuse duplicate role and group names ([#116](https://github.com/telark/telark/pull/116)) ([1061434](https://github.com/telark/telark/commit/1061434b6a2f2cdb1eeee91424d8a84d16a6fc6b))
- Answer the categories list with a list message ([#116](https://github.com/telark/telark/pull/116)) ([b4c64da](https://github.com/telark/telark/commit/b4c64da845e1b58703e96adfe744477b6adfba04))
- Drop deleted records from cached lists ([#116](https://github.com/telark/telark/pull/116)) ([288c564](https://github.com/telark/telark/commit/288c56401eca9af3f2db8ad1237aa71134203bf1))
- End the logger prefixes with a colon ([#116](https://github.com/telark/telark/pull/116)) ([342a3a0](https://github.com/telark/telark/commit/342a3a07b803a73898d4daf4dddb2ad5b2e33a17))
- Name the default storage class on new exporter claims ([#116](https://github.com/telark/telark/pull/116)) ([cbf7745](https://github.com/telark/telark/commit/cbf774563976983a06226f846e302a4b6d44a443))
- Ship the image without a shell or package manager ([#116](https://github.com/telark/telark/pull/116)) ([43ac0e3](https://github.com/telark/telark/commit/43ac0e311cb8cf9781c871b165dbd1630740a2b0))
- Clear SonarCloud's S1186 and S8209 findings ([#116](https://github.com/telark/telark/pull/116)) ([738e5e5](https://github.com/telark/telark/commit/738e5e556e46146d82b7c82aa47a6991a9f8838b))
- Recreate the stream when NATS has none ([#116](https://github.com/telark/telark/pull/116)) ([a853ae2](https://github.com/telark/telark/commit/a853ae260caa63c720d8a07b346bb4e2d7bd9c8e))
- Say which topic a publish gave up on, and why ([#116](https://github.com/telark/telark/pull/116)) ([d263cfc](https://github.com/telark/telark/commit/d263cfcd455c7b735d15c75077ea2ca7cdf77513))
- Answer a record without a spec with one 500 ([#116](https://github.com/telark/telark/pull/116)) ([e24a628](https://github.com/telark/telark/commit/e24a628300a996be59e2a33f619c29806cddf1e2))
- Fill in the values of API error messages ([#116](https://github.com/telark/telark/pull/116)) ([32093f3](https://github.com/telark/telark/commit/32093f3625a5c0da77e25897f0bd1605b65c23a7))
- Name an error's cause once in the logs ([#116](https://github.com/telark/telark/pull/116)) ([a256993](https://github.com/telark/telark/commit/a2569936564e888b2b04882c9c2e99d775d76040))
- Revalidate list tags the way browsers send them ([#116](https://github.com/telark/telark/pull/116)) ([56cef75](https://github.com/telark/telark/commit/56cef75283f5675210baba5065418826dc332de3))
- Clear the image's critical and high vulnerabilities ([#116](https://github.com/telark/telark/pull/116)) ([46ccc55](https://github.com/telark/telark/commit/46ccc5565176c66d5e90c2d42645da12090b5c1a))
- Set aria-sort, name panels as dialogs and keep labels as written ([#116](https://github.com/telark/telark/pull/116)) ([4aed844](https://github.com/telark/telark/commit/4aed844c9edc867c332d6409833224f9e52b96a0))
- Center pill text on a whole pixel ([#116](https://github.com/telark/telark/pull/116)) ([adf81d8](https://github.com/telark/telark/commit/adf81d8e6355a44a82538deb0219bc6987d5c06b))
- Clear SonarCloud's code smells ([#116](https://github.com/telark/telark/pull/116)) ([a5dc91d](https://github.com/telark/telark/commit/a5dc91d2b4735e042121db2b7741aa7b3aeff26d))
- Keep assignments when a manage panel shows no options ([#116](https://github.com/telark/telark/pull/116)) ([36fdef4](https://github.com/telark/telark/commit/36fdef40a199fd16f19e7e29275953e6ef67dda3))
- Give clickable cards and rows a native button ([#116](https://github.com/telark/telark/pull/116)) ([36b399f](https://github.com/telark/telark/commit/36b399f26576477f0cc9b42d49a23dd4b2cdd36e))
- Return focus to the opener of a panel or modal ([#116](https://github.com/telark/telark/pull/116)) ([7ba9baa](https://github.com/telark/telark/commit/7ba9baa9afdcf8d6913aaec0cc97632b8f2521e2))
- Lowercase the action in confirm messages ([#116](https://github.com/telark/telark/pull/116)) ([6c0fffc](https://github.com/telark/telark/commit/6c0fffc29da416bcaa317ee597d2759268488c05))
- Admit deletes in a terminating namespace and give the Kyverno cleanup its own account ([#116](https://github.com/telark/telark/pull/116)) ([5485035](https://github.com/telark/telark/commit/5485035a18e877dbee7d37238882a7cedb81dfaf))
- Save the model when its download finishes and offer qwen3:4b-instruct ([#116](https://github.com/telark/telark/pull/116)) ([91a465a](https://github.com/telark/telark/commit/91a465a8526aa4628e77e83cbbf1a8cd77f19121))
- Clear Sonar vulnerabilities, steady a kubelet test and bump k8s.io to 0.37.4 ([#116](https://github.com/telark/telark/pull/116)) ([a22e755](https://github.com/telark/telark/commit/a22e7556e23da69206d6ece3a07ad5afa15672fe))

### 📚 Documentation

- Add the CLI and AuthRequest to the agent rules ([#116](https://github.com/telark/telark/pull/116)) ([3710fae](https://github.com/telark/telark/commit/3710fae317da394a1a3ef7f50129af587b703815))
- Say that service binaries take no subcommand ([#116](https://github.com/telark/telark/pull/116)) ([e5cd4f2](https://github.com/telark/telark/commit/e5cd4f2246cd3c413a5921016a752cfde13679a7))
- Say what to do when an action's release tag moves ([#116](https://github.com/telark/telark/pull/116)) ([d3765aa](https://github.com/telark/telark/commit/d3765aa2ba0b6236d3927c9f91d618330f1c0002))
- Name Python 3.15 in the testing docs ([#116](https://github.com/telark/telark/pull/116)) ([638a2d8](https://github.com/telark/telark/commit/638a2d852b64b101f95a2df8ba1a0e69a7287df2))
- Add the rules from the 0.3.0 work to the agent guide ([#116](https://github.com/telark/telark/pull/116)) ([5e445e1](https://github.com/telark/telark/commit/5e445e1b0cedaafc2a84ca3280f1302dc3694adf))
- Add the rules from the 0.3.0 fixes to the agent guide ([#116](https://github.com/telark/telark/pull/116)) ([e2855f9](https://github.com/telark/telark/commit/e2855f9e7e4de73c4385d9b93d7ad38b05a6575b))
- Add the service-token, bootstrap and admission rules to the agent guide ([#116](https://github.com/telark/telark/pull/116)) ([340cd14](https://github.com/telark/telark/commit/340cd147037d8bef51a81b4e3492fd8d68306bad))
- Add the kubelet, registry, NetworkPolicy and dependency-bump rules to the agent guide ([#116](https://github.com/telark/telark/pull/116)) ([ace3eb1](https://github.com/telark/telark/commit/ace3eb19db48385d50a299b523ccaf9644606520))
- Give each fact one home and slim the agent instructions ([#116](https://github.com/telark/telark/pull/116)) ([cccdc62](https://github.com/telark/telark/commit/cccdc621c1da74c221bcd04ae98b8bf595438c04))

### 💥 Breaking Changes

- Replace the in-pod break-glass with AuthRequest objects — break-glass is now called auth everywhere:
app.auth.request.waitHours, AUTH_REQUEST_WAIT_HOURS, spec.authAlerts
(the setting resets to on) and /api/v1/auth/alerts. The in-pod
break-glass command and backfill-finalizers are gone. docs/INSTALL.md
lists the steps. ([#116](https://github.com/telark/telark/pull/116)) ([b72e7dd](https://github.com/telark/telark/commit/b72e7ddfd766a27d20ae0f8eb8bb630dd6724f2e))
- Move the exporter's in-pod commands to telark uninstall and upgrade — helm uninstall no longer clears the cleanup
finalizers, and helm upgrade no longer copies the exporter's data to
new claims. Use telark uninstall and telark upgrade, or the steps in
docs/INSTALL.md. ([#116](https://github.com/telark/telark/pull/116)) ([ad05d4a](https://github.com/telark/telark/commit/ad05d4a51c85474f920487275bb3ead3f1e1e0b3))
- Bundle Valkey, NATS's own chart and Kyverno 1.20 — Telark needs Kubernetes 1.34 or newer. Upgrade from
0.2.x with telark upgrade, which moves the stored NATS and Redis values
and copies the Redis keys into Valkey. ([#116](https://github.com/telark/telark/pull/116)) ([1a80a7f](https://github.com/telark/telark/commit/1a80a7fd13fa847760b4e063b3bb63debccc2396))
- Verify services by their ServiceAccount token and anchor the bootstrap account — pods from before 0.3.0 get 401 until they roll,
bootstrap sessions from before the upgrade end, and exec into Telark
pods needs app.security.exec.allowedUsers. ([#116](https://github.com/telark/telark/pull/116)) ([f52c34f](https://github.com/telark/telark/commit/f52c34f8a33f627aa4513412cf00813d9ef33833))

### Contributors

- [@hourki](https://github.com/hourki)

## [0.2.3](https://github.com/telark/telark/compare/v0.2.2...v0.2.3) - 2026-11-12

### 🐛 Bug Fixes

- Refuse deleting a category still in use ([#102](https://github.com/telark/telark/pull/102)) ([1db9d30](https://github.com/telark/telark/commit/1db9d30edb0cf6b7ba8c6f21ea39e10dc4dce112))
- Name API versions and skip audit dry runs ([#102](https://github.com/telark/telark/pull/102)) ([e8033ba](https://github.com/telark/telark/commit/e8033bac8ee181ad30eb4120a8c4f8775cd12cfe))

### 🖥️ Dashboard UI

v0.2.2 → [v0.2.3](https://github.com/telark/dashboard-ui/releases/tag/v0.2.3)

#### [0.2.3](https://github.com/telark/dashboard-ui/compare/v0.2.2...v0.2.3) - 2026-11-12

##### ✨ Features

- Add one Categories page ([#65](https://github.com/telark/dashboard-ui/pull/65)) ([9ab8ab0](https://github.com/telark/dashboard-ui/commit/9ab8ab0b90e0fca943b26965b5ec815b896c15f2))
- Show Signed in for members without an enrollment link ([#65](https://github.com/telark/dashboard-ui/pull/65)) ([b183e90](https://github.com/telark/dashboard-ui/commit/b183e90f931022219bf349870a3c43bb406988c5))

##### 🐛 Bug Fixes

- Fix passkey and role error handling ([#65](https://github.com/telark/dashboard-ui/pull/65)) ([929be47](https://github.com/telark/dashboard-ui/commit/929be478f01d987996070a3c19c63d9c871ac462))
- Name dialogs for screen readers ([#65](https://github.com/telark/dashboard-ui/pull/65)) ([158aee5](https://github.com/telark/dashboard-ui/commit/158aee57d701ee5190ed2c31fd41667396dadc3d))
- Show plan load errors and close the duplicate panel once ([#65](https://github.com/telark/dashboard-ui/pull/65)) ([91fe7f8](https://github.com/telark/dashboard-ui/commit/91fe7f8157909f671e1377dac295b04410174efa))
- Clear the new Sonar issues and turn off antd's click wave in tests ([#65](https://github.com/telark/dashboard-ui/pull/65)) ([c5ad79f](https://github.com/telark/dashboard-ui/commit/c5ad79fe5f15420e0bea965e64a519380ad70d14))
- Use role none on the modal click wrappers ([#65](https://github.com/telark/dashboard-ui/pull/65)) ([86bcb1e](https://github.com/telark/dashboard-ui/commit/86bcb1eee3deca63be2ab90792d494d27df63690))
- Keep the page in place during a force sync ([#65](https://github.com/telark/dashboard-ui/pull/65)) ([201e756](https://github.com/telark/dashboard-ui/commit/201e75654e5354c1b428463350c29319f7b0425a))
- Keep the bottom space on tall pages ([#65](https://github.com/telark/dashboard-ui/pull/65)) ([4257440](https://github.com/telark/dashboard-ui/commit/42574406c183ab130e016c9643f5a3aae4f3573e))
- Sort tables by keyboard and handle floating promises ([#65](https://github.com/telark/dashboard-ui/pull/65)) ([b9787d6](https://github.com/telark/dashboard-ui/commit/b9787d60a0947c88e64604e1d0bca5b7f3a45eb9))
- Shorten long role descriptions and keep their case ([#65](https://github.com/telark/dashboard-ui/pull/65)) ([eb86295](https://github.com/telark/dashboard-ui/commit/eb862956dc5ae0502c07ba3dbaee84526e19f19c))

##### 📚 Documentation

- Add the test rules ([#65](https://github.com/telark/dashboard-ui/pull/65)) ([88c67d9](https://github.com/telark/dashboard-ui/commit/88c67d9e356d42f7d10919f3d62fdc31c4179f67))
- Add the pill and poll rules ([#65](https://github.com/telark/dashboard-ui/pull/65)) ([4318396](https://github.com/telark/dashboard-ui/commit/431839661cf1182c1d9162c2466292258ec2ca61))
- Give every green pill white text in the rules ([#65](https://github.com/telark/dashboard-ui/pull/65)) ([ef54d9e](https://github.com/telark/dashboard-ui/commit/ef54d9ea828cc1bbe8cac3d4209e514882eef3ce))


### Contributors

- [@hourki](https://github.com/hourki)

## [0.2.2](https://github.com/telark/telark/compare/v0.2.1...v0.2.2) - 2026-11-07

### 🐛 Bug Fixes

- Build images on Alpine 3.23 and list contributors once ([#100](https://github.com/telark/telark/pull/100)) ([27088de](https://github.com/telark/telark/commit/27088decdbd5756f54f6627e973fe0ed7ca70beb))

### 📚 Documentation

- Call insight rule families categories ([#100](https://github.com/telark/telark/pull/100)) ([a559683](https://github.com/telark/telark/commit/a55968375c1edd190f80a7b79b1f26216f76e5c0))
- Drop a date from the agent rules ([#100](https://github.com/telark/telark/pull/100)) ([6de501f](https://github.com/telark/telark/commit/6de501ffeb20c00ed809bdd4fd3392a0b3e0861f))

### 🖥️ Dashboard UI

v0.2.1 → [v0.2.2](https://github.com/telark/dashboard-ui/releases/tag/v0.2.2)

#### [0.2.2](https://github.com/telark/dashboard-ui/compare/v0.2.1...v0.2.2) - 2026-11-07

##### ✨ Features

- Open Protect's plan panel in place ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([4b5431a](https://github.com/telark/dashboard-ui/commit/4b5431a7a3711d6c796bbea0319e163f42509ff7))
- Add member state column and role source switch ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([eee02e2](https://github.com/telark/dashboard-ui/commit/eee02e2f1da3909a9eca3572be8c234e2693f5cf))
- Add a theme switch with a light theme ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([ea44bd9](https://github.com/telark/dashboard-ui/commit/ea44bd986ffde73ecc14668d2796c8c11f781955))
- Show a bootstrap pill in the profile menu ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([3c34906](https://github.com/telark/dashboard-ui/commit/3c349068ca9b19683bcce004eb960699bcfdb0a0))

##### 🐛 Bug Fixes

- Smooth insight panels and clarify their tags ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([4e7bac3](https://github.com/telark/dashboard-ui/commit/4e7bac3729eeb9feac331f3409ff2380058dac98))
- Add view all to Home's storage box ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([f5ab48c](https://github.com/telark/dashboard-ui/commit/f5ab48c349ec7b33bbc201bc26252fc8b69ca26b))
- Clear the branch's SonarCloud findings ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([0df6b0b](https://github.com/telark/dashboard-ui/commit/0df6b0b45ef733d449d4b1e78cf1fee07ab5bfcf))
- Open tooltips on keyboard focus ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([c6c6b85](https://github.com/telark/dashboard-ui/commit/c6c6b85f7c69e2302d9af4162ead32bef6f57e5c))
- Show each storage load error once ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([a69fdfe](https://github.com/telark/dashboard-ui/commit/a69fdfe880c1d3c9285a220717cbcbb2f27cd9dc))
- Drop an empty import from the button constants ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([ec1dc8e](https://github.com/telark/dashboard-ui/commit/ec1dc8e732598074185746e033fefc9878ecc5b7))
- Defer the policies error and bump the node image ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([998eeff](https://github.com/telark/dashboard-ui/commit/998eeffab6b7b99230a9fa7ec73c956b4af15926))
- Keep insight columns on laptops and sort environment ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([d0f60db](https://github.com/telark/dashboard-ui/commit/d0f60db689e3edc72debe0d0b32130773f6d80ab))
- Show one error state for failed loads ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([e96564e](https://github.com/telark/dashboard-ui/commit/e96564e27cb79eba5d58638ade0397fd2e92d9d3))
- Space settings cards on one scale ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([08c4b96](https://github.com/telark/dashboard-ui/commit/08c4b96237af2ff5098139357b7ba3dc9f8171aa))
- Clear Sonar findings on the polish branch ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([9ddce1d](https://github.com/telark/dashboard-ui/commit/9ddce1dab534c42facb7ac97c312419be5ae0151))
- Open modals faster and polish two status displays ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([cfdbf10](https://github.com/telark/dashboard-ui/commit/cfdbf10f29ef7073e199920b255762c4d43391b6))

##### ⚡ Performance

- Load motion features through LazyMotion ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([617b6dd](https://github.com/telark/dashboard-ui/commit/617b6dd54a0cf928e800014d31dca4775a76b952))

##### 📚 Documentation

- Update agent rules for pills and locked roles ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([8fc0e2b](https://github.com/telark/dashboard-ui/commit/8fc0e2b3b22e4ed9ad29c701d630c8e0fb7da379))
- Update agent rules for the theme ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([9a17e3e](https://github.com/telark/dashboard-ui/commit/9a17e3e3c33c4eff2c4e3fdc7afc60969edb06df))
- Add the new SonarCloud rules ([#64](https://github.com/telark/dashboard-ui/pull/64)) ([17005b5](https://github.com/telark/dashboard-ui/commit/17005b55346fc0f4d6f77229e7357b6f7c297451))


### Contributors

- [@hourki](https://github.com/hourki)

## [0.2.1](https://github.com/telark/telark/compare/v0.2.0...v0.2.1) - 2026-11-03

### ✨ Features

- Report the reports volume usage ([#94](https://github.com/telark/telark/pull/94)) ([0f301cf](https://github.com/telark/telark/commit/0f301cf04fdc69ba04e3875ea74d31c984d803b5))

### 🐛 Bug Fixes

- Check text inputs before every write ([#94](https://github.com/telark/telark/pull/94)) ([f7e496a](https://github.com/telark/telark/commit/f7e496a6b225cdc5e092c64f348e01622e197705))
- Check sign-in and Google settings inputs ([#94](https://github.com/telark/telark/pull/94)) ([692f11d](https://github.com/telark/telark/commit/692f11da9de13eea1fa4fef66f394a3a58acc21c))
- Check plan inputs ([#94](https://github.com/telark/telark/pull/94)) ([3c9150a](https://github.com/telark/telark/commit/3c9150a146c0a0aa4a0eee42a75fcd678f60ae73))
- Read report storage capacity through the dynamic client ([#94](https://github.com/telark/telark/pull/94)) ([7f8f719](https://github.com/telark/telark/commit/7f8f71961d5c13112a9512e54470ffbac729168a))

### 🖥️ Dashboard UI

v0.2.0 → [v0.2.1](https://github.com/telark/dashboard-ui/releases/tag/v0.2.1)

#### [0.2.1](https://github.com/telark/dashboard-ui/compare/v0.2.0...v0.2.1) - 2026-11-03

##### ✨ Features

- Show report storage, and split the Discovery and Storage settings ([#56](https://github.com/telark/dashboard-ui/pull/56)) ([1d6d741](https://github.com/telark/dashboard-ui/commit/1d6d741fb7c27f7e256ffd65c99cd064ce746fbf))

##### 🐛 Bug Fixes

- Rework the user menu and avatar rings ([#56](https://github.com/telark/dashboard-ui/pull/56)) ([0f24831](https://github.com/telark/dashboard-ui/commit/0f24831e649b87f93f474b337f6b47add287f302))
- Keep sidebar items still while it opens and closes ([#56](https://github.com/telark/dashboard-ui/pull/56)) ([180a34a](https://github.com/telark/dashboard-ui/commit/180a34a4ddd48d8ac1bc2a6f6477e0ff6ff10de3))
- One style for field errors and empty dropdowns ([#56](https://github.com/telark/dashboard-ui/pull/56)) ([193d777](https://github.com/telark/dashboard-ui/commit/193d7778cccd74e6774f565007614067c24cc80b))
- Cap, clean and trim every text field ([#56](https://github.com/telark/dashboard-ui/pull/56)) ([46898ec](https://github.com/telark/dashboard-ui/commit/46898ec78b9dd4ed88af5fb217240742c9ef5d42))

##### Contributors

- [@hourki](https://github.com/hourki)


### Contributors

- [@hourki](https://github.com/hourki)

## [0.2.0](https://github.com/telark/telark/compare/v0.1.2...v0.2.0) - 2026-10-27

### ✨ Features

- Keep stored data valid across upgrades ([#87](https://github.com/telark/telark/pull/87)) ([0acc3f8](https://github.com/telark/telark/commit/0acc3f8c68b5ce3c065cee65a4b7a424310d4cd3))
- Send new critical incidents to every Insights reader ([#87](https://github.com/telark/telark/pull/87)) ([3775863](https://github.com/telark/telark/commit/377586385fe8301128a2903c1225f0ab5fc1d078))
- Keep a plan's reports on delete and delete any report ([#87](https://github.com/telark/telark/pull/87)) ([1c6e491](https://github.com/telark/telark/commit/1c6e4914837ae3f609ed782a006d9409ad1e1a01))
- Add plan kinds and repeating windows ([#87](https://github.com/telark/telark/pull/87)) ([c3acb36](https://github.com/telark/telark/commit/c3acb3666286c36815641e68c6bd6379d2509302))
- Push list changes over SSE and deliver webhooks ([#87](https://github.com/telark/telark/pull/87)) ([6c6d08e](https://github.com/telark/telark/commit/6c6d08e832ce4970e68a221a3a483308b33cb68c))
- Move plan policies to Kyverno's CEL ValidatingPolicy ([#87](https://github.com/telark/telark/pull/87)) ([53aa48c](https://github.com/telark/telark/commit/53aa48c3ef16ee4b97846e21ea3599ee37a0bde3))
- Pin the bootstrap account and approve break-glass requests ([#87](https://github.com/telark/telark/pull/87)) ([3da00e2](https://github.com/telark/telark/commit/3da00e238facefdb7e3ea87c1885e57948fd280c))
- Keep the browser session in an HttpOnly cookie ([#87](https://github.com/telark/telark/pull/87)) ([aed085b](https://github.com/telark/telark/commit/aed085b517904464326c0b24cfad5743217685aa))
- Rate limit the public sign-in starts ([#87](https://github.com/telark/telark/pull/87)) ([c870c82](https://github.com/telark/telark/commit/c870c82531373f1013b99d3ed8a9908fbf9c5c4c))
- Keep the bootstrap account private ([#87](https://github.com/telark/telark/pull/87)) ([be49807](https://github.com/telark/telark/commit/be49807da82bb61ac2191565241c04cb7e900bf2))
- Group the security values under app.security and shorten the notes ([#87](https://github.com/telark/telark/pull/87)) ([d605994](https://github.com/telark/telark/commit/d605994fb2b060fbe96420a9890a44607980cb9a))
- Make the break-glass wait a chart value and cover the patch lines ([#87](https://github.com/telark/telark/pull/87)) ([765340e](https://github.com/telark/telark/commit/765340ed540bc4a1b6c5e25752cf2f2f388173c0))

### 🐛 Bug Fixes

- Sign registration entries and harden break-glass links ([#87](https://github.com/telark/telark/pull/87)) ([c40aefb](https://github.com/telark/telark/commit/c40aefb5bc842fcf4abcf4bf82ad01077030a26d))
- Size ephemeral storage, and let auth wait 180 s for Redis ([#87](https://github.com/telark/telark/pull/87)) ([77936cf](https://github.com/telark/telark/commit/77936cf370eae179c2bc292c3602df9b288adc39))
- List the exporter Role's resources instead of wildcards ([#87](https://github.com/telark/telark/pull/87)) ([72adab4](https://github.com/telark/telark/commit/72adab47fa0785e8abacaa255524b005864c8f59))
- Release the force-sync lock with WithoutCancel ([#87](https://github.com/telark/telark/pull/87)) ([fedfd3b](https://github.com/telark/telark/commit/fedfd3b9372de5c7b45531f9e8739940ca1e8693))
- Refuse unknown deny rules on role writes ([#87](https://github.com/telark/telark/pull/87)) ([baa1107](https://github.com/telark/telark/commit/baa110795afcdba3a0f57a082b64c2e7a474ca0f))
- Keep an app's images, ports and env keys in order ([#87](https://github.com/telark/telark/pull/87)) ([4909ce3](https://github.com/telark/telark/commit/4909ce36f7c2ee37a28590a238853c6a95b21c05))
- Make break-glass recovery deny-only, link first and wipe after ([#87](https://github.com/telark/telark/pull/87)) ([f20fe9b](https://github.com/telark/telark/commit/f20fe9b6868cb35c4c727ed71a7a11665398d3a9))
- Retry break-glass's last passkey look and state the one-replica limit ([#87](https://github.com/telark/telark/pull/87)) ([ca3b647](https://github.com/telark/telark/commit/ca3b64761b25971dbf10f36490771b5e492da65e))

### 🖥️ Dashboard UI

v0.1.2 → [v0.2.0](https://github.com/telark/dashboard-ui/releases/tag/v0.2.0)

#### [0.2.0](https://github.com/telark/dashboard-ui/compare/v0.1.2...v0.2.0) - 2026-10-27

##### ✨ Features

- Make the plan page prove the plan works ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([47bb137](https://github.com/telark/dashboard-ui/commit/47bb1376ad18a6c845927be6b3becbc478a01ffd))
- Add Get started, app protection status and the create review ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([2ee1b4c](https://github.com/telark/dashboard-ui/commit/2ee1b4ca94a32c9d434f03175abaaade7978a8b1))
- Open critical incidents from the bell ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([3d50e8b](https://github.com/telark/dashboard-ui/commit/3d50e8bf11d5144a2c3b80d9ea1a2eda3dcdceb9))
- Add Needs attention, docs links and help on empty Applications ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([14687be](https://github.com/telark/dashboard-ui/commit/14687be35b056c1a1b0bc640a3f2b219d592f80b))
- Keep a plan's reports on delete and delete any report ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([701af3d](https://github.com/telark/dashboard-ui/commit/701af3d513bfa88f392aabcfd9916dd624121c0a))
- Add plan kinds and repeating windows ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([fd23a06](https://github.com/telark/dashboard-ui/commit/fd23a06e21a88525bc9f21c2d41b7fbe6f80600f))
- Update the bell from the live stream ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([54c2363](https://github.com/telark/dashboard-ui/commit/54c23636bfe26673cb45936099e8511129a19941))
- Approve break-glass requests from the dashboard ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([8e2b617](https://github.com/telark/dashboard-ui/commit/8e2b617234ffa4e9e3b18d7c135b630536fa4c6f))
- Keep the session in an HttpOnly cookie ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([b66d401](https://github.com/telark/dashboard-ui/commit/b66d4018157fba78340dbacbad749d3214594b0c))
- Rework the cards and the application pages ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([af3a62c](https://github.com/telark/dashboard-ui/commit/af3a62cc1b3130a4457f6b82f7621cda5b9de1d8))
- Let the bootstrap account choose break-glass alerts ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([0e59809](https://github.com/telark/dashboard-ui/commit/0e59809bbf1a318fd9ef6f9dc251da5a96c6891a))
- Restyle protection plans like applications ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([54cebd4](https://github.com/telark/dashboard-ui/commit/54cebd44924673526e962f0c6945ddc9d5581ba1))
- Restyle the home boxes like the cards ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([f8e1316](https://github.com/telark/dashboard-ui/commit/f8e1316c457e5742332a5b2d03a8537b9e592a63))
- Make recovery deny-only and show Admins only the requests ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([b8843f3](https://github.com/telark/dashboard-ui/commit/b8843f326347b36756e49fd1f4ba6f6c3353da16))
- Show the configured break-glass wait ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([d126d71](https://github.com/telark/dashboard-ui/commit/d126d7129a97c4033110459f44a1dde7ab806c45))

##### 🐛 Bug Fixes

- Read enrollment links from the URL fragment ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([fbf107a](https://github.com/telark/dashboard-ui/commit/fbf107a9b24ecf24514376802c445b3e4f323aca))
- Show facts as text, confirm wide grants and fix pill contrast ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([685fa85](https://github.com/telark/dashboard-ui/commit/685fa85c5716a3d3838b8cc71ac47b5be6281358))
- Fix zero-plan protection status, empty-state copy and headings ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([8b4aa07](https://github.com/telark/dashboard-ui/commit/8b4aa07dc104e5a7a84b44a32984fb955c786a6b))
- Use gold warnings, a readable red and no blue pills ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([a1053e3](https://github.com/telark/dashboard-ui/commit/a1053e371873ab2bbde2c181fcdaa33b31eabac0))
- Show an error state with Retry on the detail pages ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([03264a8](https://github.com/telark/dashboard-ui/commit/03264a8457ed8bb35bbe888179cb03fb6f0ad78c))
- Drop the Members bootstrap pill and fix Home and group copy ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([e4e450d](https://github.com/telark/dashboard-ui/commit/e4e450d22903326d6a92e5d30b6754f8ae32eff6))
- Give each color one job ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([eeb1d0d](https://github.com/telark/dashboard-ui/commit/eeb1d0d343c41456883693cbe784f9251fdc65dc))
- Keep a toolbar button readable when it disables itself ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([3bbcbda](https://github.com/telark/dashboard-ui/commit/3bbcbda1629dfb8f122d0672f4eab7737c0d7b12))
- Center page empty states ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([3d4c0db](https://github.com/telark/dashboard-ui/commit/3d4c0db93e07deb4273e25a48e0910aa023f310e))
- Make dialog notes neutral ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([281c824](https://github.com/telark/dashboard-ui/commit/281c824402651b087e7a58d612321888a9e8cde0))
- Show a check in the empty notifications panel ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([d833fd8](https://github.com/telark/dashboard-ui/commit/d833fd83e9451d329a26414b5b68dc17934fe224))
- Clear the noticed UI issues ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([2d979fd](https://github.com/telark/dashboard-ui/commit/2d979fdec85ded88eb90714bed17c94ec30b88d3))
- Clear the SonarCloud findings and the Firefox empty-state gap ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([ee455f0](https://github.com/telark/dashboard-ui/commit/ee455f0a2cb13bf840d4ff533e998e054b3dbf6b))

##### 📚 Documentation

- State the chart's CPU limit per mode ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([2ba1409](https://github.com/telark/dashboard-ui/commit/2ba1409460f60cc7bb27a7f085ce251e6890a2f9))
- State CI, the new red's contrast and the color rules in the agent rules ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([cca65b9](https://github.com/telark/dashboard-ui/commit/cca65b90cfbaa3f3ce389fa7a46c128fb6906985))
- State the plan card, picker, loader, empty-state and home box rules ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([9797f55](https://github.com/telark/dashboard-ui/commit/9797f55a405dfdaa07ce776c4af06a3c7705386f))
- Point CLAUDE.md at AGENTS.md and add the SonarCloud rules ([#53](https://github.com/telark/dashboard-ui/pull/53)) ([64606c0](https://github.com/telark/dashboard-ui/commit/64606c0181b19d9a590af3295cacd7bb1f9d342f))

##### Contributors

- [@hourki](https://github.com/hourki)


### Contributors

- [@hourki](https://github.com/hourki)

## [0.1.2](https://github.com/telark/telark/compare/v0.1.1...v0.1.2) - 2026-10-15

### 🐛 Bug Fixes

- Adjsut CHANGELOG ([#80](https://github.com/telark/telark/pull/80)) ([5c6e11c](https://github.com/telark/telark/commit/5c6e11caf5a3d1cdbb32b99f40c9bd7e7f123872))
- Name a suspended account in its 403 ([#84](https://github.com/telark/telark/pull/84)) ([f372d85](https://github.com/telark/telark/commit/f372d85a51a7fdf7205e53e0d40b0c3d40d05d1a))
- Let go-webauthn verify every passkey registration ([#84](https://github.com/telark/telark/pull/84)) ([11254dd](https://github.com/telark/telark/commit/11254dd75777d5439f69e86f2c87124ba545149c))
- Spend an enrollment link only when a passkey is saved ([#84](https://github.com/telark/telark/pull/84)) ([74e35ab](https://github.com/telark/telark/commit/74e35ab403d1f42eecc8caf6cbdb3be5732f1ae5))
- Print clear break-glass enroll steps ([#84](https://github.com/telark/telark/pull/84)) ([29f9d15](https://github.com/telark/telark/commit/29f9d159f4af5d75bd2142ecb700e0b4e70b68fa))
- Fix auth lint issue ([#84](https://github.com/telark/telark/pull/84)) ([cc4926e](https://github.com/telark/telark/commit/cc4926ef238e404e8fae2df3ad3f80653416cd9c))

### 🔐 Security

- Build on Go 1.27.2 for its standard library fixes ([#84](https://github.com/telark/telark/pull/84)) ([01a0637](https://github.com/telark/telark/commit/01a06370e57cfb23ec5f481cba0669c7b8f7dd3e))
- Bump golang.org/x/net to v0.61.0 ([#84](https://github.com/telark/telark/pull/84)) ([f38463e](https://github.com/telark/telark/commit/f38463e2bdcb564bca3ab4d2d3ddfe4f9548c001))

### 📚 Documentation

- Recommend a second passkey for the bootstrap admin ([#84](https://github.com/telark/telark/pull/84)) ([e3050d3](https://github.com/telark/telark/commit/e3050d3c8b45c95050ede2620ce59ab83dfb8a13))
- Add new passkeys requirements ([#84](https://github.com/telark/telark/pull/84)) ([9089d84](https://github.com/telark/telark/commit/9089d84e78b3849cd1083a2a62a045623fb62b98))
- Lint with the golangci-lint version CI pins ([#84](https://github.com/telark/telark/pull/84)) ([79b748b](https://github.com/telark/telark/commit/79b748b3fec08bb04c8e0b173375dc8502eb2b74))

### 🖥️ Dashboard UI

v0.1.1 → [v0.1.2](https://github.com/telark/dashboard-ui/releases/tag/v0.1.2)

#### [0.1.2](https://github.com/telark/dashboard-ui/compare/v0.1.1...v0.1.2) - 2026-10-15

##### 🐛 Bug Fixes

- End the session when the account is suspended ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([a131018](https://github.com/telark/dashboard-ui/commit/a131018e5fa7b53cb944177ec5f6ed8cd1b5ca16))
- Show the model runtime and the model details as one list ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([14195e7](https://github.com/telark/dashboard-ui/commit/14195e7250d323ca421c965b694ad9a1c82614de))
- Name Google in sign-in settings and color links from the theme ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([66a08c8](https://github.com/telark/dashboard-ui/commit/66a08c8d6572a70ff5a6571a6a77ee9f8abf9966))
- Give panels and dialogs one footer from the theme ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([3440411](https://github.com/telark/dashboard-ui/commit/344041178271237fa3963d6a06cb85e8eb441a49))
- Show a user-switch icon for the account-state action ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([26e2a7e](https://github.com/telark/dashboard-ui/commit/26e2a7ebf13720f323d4d51122a14be08353f594))
- Point the auth footer's terms link at the license page ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([b0534b8](https://github.com/telark/dashboard-ui/commit/b0534b8aeb5d39b476796efe834f2e3af8f312f2))
- Name a next step in every no-passkey message ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([ee77775](https://github.com/telark/dashboard-ui/commit/ee777753cadbf4fa47b96c883eb39a5c5a7b07ba))
- Show each login error once, in the card ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([d310771](https://github.com/telark/dashboard-ui/commit/d310771d7004215c8ac0e67963dc67fc1c7cbd53))
- Keep the enrollment link through a failed passkey prompt ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([a9cd0db](https://github.com/telark/dashboard-ui/commit/a9cd0db66aec8dcbbc0f57fe107a8d177f507302))
- Drop the green glow behind the login brand panel ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([9d851bd](https://github.com/telark/dashboard-ui/commit/9d851bd411c73d27eedc4f5c5e8bc9f4d7d1de7d))
- Measure element width when the node attaches ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([60e6d98](https://github.com/telark/dashboard-ui/commit/60e6d9884536325182e2cbe22e62452ca821e81d))
- Show absolute times on focus and to screen readers ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([9473eb2](https://github.com/telark/dashboard-ui/commit/9473eb20b422dc1392efefb0635c21e7b833cc13))
- Align colors, labels, confirms and home icons ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([a8e825f](https://github.com/telark/dashboard-ui/commit/a8e825f4c6c7082fd85881c856def16024f733d1))
- Say what an audit plan does and download reports from one button ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([f775396](https://github.com/telark/dashboard-ui/commit/f7753963bf07279c724c1ff5a5cae9e82300a0ee))
- Open at once, keep input on a failed save and manage focus ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([0fa83d3](https://github.com/telark/dashboard-ui/commit/0fa83d33a44057cc10ecfc7163eda0667798332c))
- Pin row actions, keep tables still and open rows from the keyboard ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([70124bf](https://github.com/telark/dashboard-ui/commit/70124bf8a27ed514407f942dd457dd30a2415ead))
- Load the right values, enable Save only on a change, clear warnings ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([b8751e9](https://github.com/telark/dashboard-ui/commit/b8751e930f7621735b75916505557dc01473a0b2))
- Split the member, group and role view panels into tabs ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([089a82b](https://github.com/telark/dashboard-ui/commit/089a82b1b4e3477a743361f36eb20a6d86481836))

##### ⚡ Performance

- Load less up front, poll less and re-render less ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([5cc4881](https://github.com/telark/dashboard-ui/commit/5cc4881c180620dbceb7b219a5caa1636ff81a1a))
- Start the sidebar slide at once and keep navigation light ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([99e88ef](https://github.com/telark/dashboard-ui/commit/99e88efbfd9b7812a79716a5e3befc83fec55053))

##### 📚 Documentation

- Describe the view panel tabs, stacked panels and role rows ([#46](https://github.com/telark/dashboard-ui/pull/46)) ([27b8f76](https://github.com/telark/dashboard-ui/commit/27b8f76c1b4150849440cc39add2ee808c69ede4))

##### Contributors

- [@hourki](https://github.com/hourki)


### Contributors

- [@hourki](https://github.com/hourki)

## [0.1.1](https://github.com/telark/telark/compare/v0.1.0...v0.1.1) - 2026-10-08

### 🐛 Bug Fixes

- Delete the old model on a model switch
- Issue break-glass tokens as invites
- Never block on NATS, fully reset apps
- Add missing shared types
- Compute role priority from saved scopes
- Unblock drains and run without persistence

### 📚 Documentation

- Note metrics-server can be disabled when the cluster runs one
- Document trust boundaries and the VPA upgrade
- Add the copyright line to every license and publish Alpine sources with complete notices

### 🖥️ Dashboard UI

v0.1.0 → [v0.1.1](https://github.com/telark/dashboard-ui/releases/tag/v0.1.1)

#### [0.1.1](https://github.com/telark/dashboard-ui/compare/v0.1.0...v0.1.1) - 2026-10-08

##### 🐛 Bug Fixes

- Read refusal codes, keep enroll links
- Merge the Insights cards, refresh on save
- Show group-role access, focus row actions
- Keep disabled buttons dimmed

##### 📚 Documentation

- Add copyright, carve-out and notices
- List the port-forward commands

##### Contributors

- [@hourki](https://github.com/hourki)

## [0.1.0] - 2026-10-04

### ✨ Features

- Add missing tests for all services to cover at least 30% for coverage and 50% for auth and exporte, add new contributions and conventions rules and optimize the starter kit docs
- Resolve actor names and let users read their own profile
- Add passkey enrollment links
- Redis password and the Enrolled state
- Install on any default storage class

### 🐛 Bug Fixes

- Adjust ui config and remove leftovers in docs
- Remove unused inputs from GHA
- Update services versions manually due to broken workflows (cosign issues)
- Fix ListCleanupViews parsing by setting views in nested items
- Remove legacy k6 code ([#60](https://github.com/telark/telark/pull/60))
- Support one single bootstrap admin instead of a list ([#64](https://github.com/telark/telark/pull/64))
- Harden authz, discovery and chart for MVP ([#65](https://github.com/telark/telark/pull/65))
- Bootstrap user should no longer be able to change his email as its locked with the chart config.
- Harden login states and membership deletes
- Harden guards, rollbacks and CI for MVP
- Size from measured load, add probes
- Hide the own namespace from pickers, drop the fetch interval
- Break-glass serves the bootstrap admin only
- Use stashed deps on build ([#75](https://github.com/telark/telark/pull/75))

### 📚 Documentation

- Product-led README, getting started and concepts; tighten every… ([#56](https://github.com/telark/telark/pull/56))
- Add go linters to make-lint command ([#62](https://github.com/telark/telark/pull/62))
- Simplify the docs and fix stale claims
- Add third-party notices and known limitations

### Contributors

- [@actions-user](https://github.com/actions-user)
- [@hourki](https://github.com/hourki)

[0.1.0]: https://github.com/telark/telark/releases/tag/v0.1.0

