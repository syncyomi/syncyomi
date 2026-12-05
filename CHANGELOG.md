# Changelog

## [1.9.0](https://github.com/syncyomi/syncyomi/compare/v1.8.1...v1.9.0) (2026-12-05)


### New Features

* **sync:** sync client-defined item kinds ([#382](https://github.com/syncyomi/syncyomi/issues/382)) ([a1265e1](https://github.com/syncyomi/syncyomi/commit/a1265e170b4aa78f5f6b5a13e8b5898e8dbca004))


### Documentation

* explain the CrowdSec AppSec 403 on sync uploads behind Traefik ([#381](https://github.com/syncyomi/syncyomi/issues/381)) ([4923346](https://github.com/syncyomi/syncyomi/commit/4923346720345272b8511cc15822811105638093))

## [1.8.1](https://github.com/syncyomi/syncyomi/compare/v1.8.0...v1.8.1) (2026-12-03)


### Bug Fixes

* **config:** start with passkeys off when webauthnOrigin cannot work ([#376](https://github.com/syncyomi/syncyomi/issues/376)) ([328eb6b](https://github.com/syncyomi/syncyomi/commit/328eb6bc2096a3124f79d053556231e0b76f6b7f))

## [1.8.0](https://github.com/syncyomi/syncyomi/compare/v1.7.4...v1.8.0) (2026-12-02)


### New Features

* **auth:** change the web UI password from the UI or the command line ([#342](https://github.com/syncyomi/syncyomi/issues/342)) ([d62718f](https://github.com/syncyomi/syncyomi/commit/d62718f4c79305ff6766ecaac9e59674bbcf2bc9))
* **auth:** hash passwords with the RFC 9106 profile and upgrade old hashes at login ([#346](https://github.com/syncyomi/syncyomi/issues/346)) ([1fe251a](https://github.com/syncyomi/syncyomi/commit/1fe251a6dcd4e3b225d0db633f7090231a705f20))
* **auth:** sign in with passkeys ([#348](https://github.com/syncyomi/syncyomi/issues/348)) ([2e588cd](https://github.com/syncyomi/syncyomi/commit/2e588cd88a37d4e254aca54850b14e967aa7df2b))
* **sync:** accept a client action time for tombstones ([#340](https://github.com/syncyomi/syncyomi/issues/340)) ([395b883](https://github.com/syncyomi/syncyomi/commit/395b8838e6e01ff80db851bc99a8548680091a8a))
* **sync:** answer a full sync in parts with only what the client lacks ([#368](https://github.com/syncyomi/syncyomi/issues/368)) ([ba9766b](https://github.com/syncyomi/syncyomi/commit/ba9766bdfcda6770a959652e9a9ba7d140d44b52))
* **sync:** carry tombstones explicitly in deltas ([#338](https://github.com/syncyomi/syncyomi/issues/338)) ([626ad49](https://github.com/syncyomi/syncyomi/commit/626ad49814611949f794f4c43db82999108f2b27))
* **sync:** log each merge and guard its cost against library size ([#366](https://github.com/syncyomi/syncyomi/issues/366)) ([392945b](https://github.com/syncyomi/syncyomi/commit/392945bd93f29af671e2a5f078cf9d274994893a))
* **sync:** unified tombstone deletion and delta propagation ([#335](https://github.com/syncyomi/syncyomi/issues/335)) ([bb752c3](https://github.com/syncyomi/syncyomi/commit/bb752c392941b7e8bff9a8ac8456d690afba322e))
* **web:** sign in with passkeys and manage them in settings ([#349](https://github.com/syncyomi/syncyomi/issues/349)) ([aab274b](https://github.com/syncyomi/syncyomi/commit/aab274be6c0be8fa0bcbd902179057205ca0f394))


### Bug Fixes

* **auth:** hide which usernames exist from login timing and logs ([#344](https://github.com/syncyomi/syncyomi/issues/344)) ([8092c3f](https://github.com/syncyomi/syncyomi/commit/8092c3fe021cf3798ee7d7f74c8dc72f68c3710a))
* **backup:** bound the size and record count of a decoded upload ([#364](https://github.com/syncyomi/syncyomi/issues/364)) ([d6f18f7](https://github.com/syncyomi/syncyomi/commit/d6f18f7019c4507391073a4a60397aa07cc99dca))
* **e2e:** fail a suwayomi scenario as soon as the server crashes on startup ([#365](https://github.com/syncyomi/syncyomi/issues/365)) ([6894001](https://github.com/syncyomi/syncyomi/commit/689400126d732afaba4cbfe6393fcc1b9a083d20))
* **e2e:** keep the test servers and device syncs on the local machine ([#372](https://github.com/syncyomi/syncyomi/issues/372)) ([8b32b6b](https://github.com/syncyomi/syncyomi/commit/8b32b6b5a6e1ae861c0341f046d9781585ceada3))
* **e2e:** retry a repeatable adb command after a mid-command drop ([#367](https://github.com/syncyomi/syncyomi/issues/367)) ([e523c65](https://github.com/syncyomi/syncyomi/commit/e523c652eb651667fa5d529ce0d9e533ab229e99))
* **http:** send the session cookie cross-origin only to configured origins ([#345](https://github.com/syncyomi/syncyomi/issues/345)) ([a13bdec](https://github.com/syncyomi/syncyomi/commit/a13bdecefe33b6ce01f2a092c4b016fc4dc4690a))
* **sync:** commit a started merge and hold the write lock only while writing ([#362](https://github.com/syncyomi/syncyomi/issues/362)) ([e51717a](https://github.com/syncyomi/syncyomi/commit/e51717ac2efe0adf4957b91693af42942943bcd7))
* **sync:** normalize sync timestamps to seconds ([#336](https://github.com/syncyomi/syncyomi/issues/336)) ([90b4007](https://github.com/syncyomi/syncyomi/commit/90b40072c0823e2b9e10365107552061827c333a))
* **user:** store the first user with one conditional insert ([#361](https://github.com/syncyomi/syncyomi/issues/361)) ([64369ca](https://github.com/syncyomi/syncyomi/commit/64369ca26800704d76423812c926f631d44b401e))


### Other Changes

* **sync:** render the backup on demand instead of on every merge ([#360](https://github.com/syncyomi/syncyomi/issues/360)) ([910bc5c](https://github.com/syncyomi/syncyomi/commit/910bc5c1de11f743c1aa05ea64782e7bb336bed3))


### Documentation

* add a guide for running behind SSO or an access proxy ([#374](https://github.com/syncyomi/syncyomi/issues/374)) ([f80c5d2](https://github.com/syncyomi/syncyomi/commit/f80c5d27ec785256ab6d36f38adebb1f32db0689))

## [1.7.4](https://github.com/syncyomi/syncyomi/compare/v1.7.3...v1.7.4) (2026-10-29)


### Bug Fixes

* **http:** require session auth for admin routes ([#312](https://github.com/syncyomi/syncyomi/issues/312)) ([90e5eed](https://github.com/syncyomi/syncyomi/commit/90e5eed3df6eaa082ee4760ed36bbb9b878dee74))

## [1.7.3](https://github.com/syncyomi/syncyomi/compare/v1.7.2...v1.7.3) (2026-10-27)


### Bug Fixes

* **sync:** merge reading history independently of its manga ([#309](https://github.com/syncyomi/syncyomi/issues/309)) ([eda60c9](https://github.com/syncyomi/syncyomi/commit/eda60c91a2230176744f4bcdf26a23b034fdf1f2))


### Other Changes

* **e2e:** pin pnpm from web/package.json before cache setup ([#297](https://github.com/syncyomi/syncyomi/issues/297)) ([6772d10](https://github.com/syncyomi/syncyomi/commit/6772d10a7f17b88786bca3249ffa9edbffabb30d))


### Tests

* **e2e:** cover library removal, unread, history and Mihon restore ([#310](https://github.com/syncyomi/syncyomi/issues/310)) ([580274d](https://github.com/syncyomi/syncyomi/commit/580274d5f7a3106b8eeb24700d96da95607e56cd))
* **e2e:** retry Maestro flows after an adb transport drop post-launch ([#298](https://github.com/syncyomi/syncyomi/issues/298)) ([d90ae6b](https://github.com/syncyomi/syncyomi/commit/d90ae6bffb4c4116c48e4fb9fa013c99bd9d62b8))


### Dependencies

* bump docker/login-action from 4.6.0 to 4.7.0 ([#306](https://github.com/syncyomi/syncyomi/issues/306)) ([100c1c0](https://github.com/syncyomi/syncyomi/commit/100c1c0a6af5bbeca8d25b6a363e1835bb499b11))
* bump golang from 1.27.2-alpine3.23 to 1.27.3-alpine3.23 ([#304](https://github.com/syncyomi/syncyomi/issues/304)) ([8767f7e](https://github.com/syncyomi/syncyomi/commit/8767f7e3929de4841a64a844caf5a834a9b231d6))
* bump happy-dom in /web in the npm-minor-patch group ([#302](https://github.com/syncyomi/syncyomi/issues/302)) ([a8afa0f](https://github.com/syncyomi/syncyomi/commit/a8afa0f37c29995aa849d7c05cfa16ae87976470))
* bump modernc.org/sqlite ([#305](https://github.com/syncyomi/syncyomi/issues/305)) ([a3080a6](https://github.com/syncyomi/syncyomi/commit/a3080a63c658bdbe758c1ac525d4ffd3a5e2837e))
* bump pnpm/action-setup from 4 to 6 ([#301](https://github.com/syncyomi/syncyomi/issues/301)) ([3a1d400](https://github.com/syncyomi/syncyomi/commit/3a1d400adec97b737f35a9ad1c73764f1a34b565))
* bump the npm-minor-patch group in /web with 2 updates ([#300](https://github.com/syncyomi/syncyomi/issues/300)) ([750079c](https://github.com/syncyomi/syncyomi/commit/750079c829ef2cf01bf935f23b98349dec67dbe9))
* bump vite from 8.3.4 to 8.3.5 in /web in the npm-minor-patch group ([#307](https://github.com/syncyomi/syncyomi/issues/307)) ([58408f2](https://github.com/syncyomi/syncyomi/commit/58408f27eb613a51d345e698d8f9b188ecbc26fc))

## [1.7.2](https://github.com/syncyomi/syncyomi/compare/v1.7.1...v1.7.2) (2026-10-22)


### Bug Fixes

* **backup:** preserve manga categories when harmonizing category UIDs ([#295](https://github.com/syncyomi/syncyomi/issues/295)) ([35dd2fa](https://github.com/syncyomi/syncyomi/commit/35dd2fa69fd53eaf191286ac37bb36ecb49d2d4f))


### Dependencies

* bump @tanstack/vue-query in /web in the npm-minor-patch group ([#293](https://github.com/syncyomi/syncyomi/issues/293)) ([1753e55](https://github.com/syncyomi/syncyomi/commit/1753e55001ed6463ea3b62093b9029144a67130e))
* bump happy-dom from 20.14.6 to 21.0.3 in /web ([#292](https://github.com/syncyomi/syncyomi/issues/292)) ([f09ca6d](https://github.com/syncyomi/syncyomi/commit/f09ca6df941d5fce1087e761c3f31a81fe48b819))
* bump postcss in /web in the npm-minor-patch group ([#296](https://github.com/syncyomi/syncyomi/issues/296)) ([9e5cb42](https://github.com/syncyomi/syncyomi/commit/9e5cb428e74d7362eb2364b0204a8629dfde3f27))

## [1.7.1](https://github.com/syncyomi/syncyomi/compare/v1.7.0...v1.7.1) (2026-10-19)


### Dependencies

* bump github.com/go-chi/chi/v5 ([#284](https://github.com/syncyomi/syncyomi/issues/284)) ([5e93ce1](https://github.com/syncyomi/syncyomi/commit/5e93ce12dcb97d9413dcd9b382b0fd1d8954fd1e))
* bump github.com/go-chi/chi/v5 ([#290](https://github.com/syncyomi/syncyomi/issues/290)) ([6837c2e](https://github.com/syncyomi/syncyomi/commit/6837c2e6278e868b96e30232746da7f637bd7583))
* bump postcss in /web in the npm-minor-patch group ([#288](https://github.com/syncyomi/syncyomi/issues/288)) ([0bd0548](https://github.com/syncyomi/syncyomi/commit/0bd054877759bfc9f524a199128ca82838956fe5))
* bump the npm-minor-patch group in /web with 2 updates ([#285](https://github.com/syncyomi/syncyomi/issues/285)) ([c58f2e3](https://github.com/syncyomi/syncyomi/commit/c58f2e345992f4e107721249e8f5cb4b1597020d))
* bump the npm-minor-patch group in /web with 2 updates ([#289](https://github.com/syncyomi/syncyomi/issues/289)) ([1837296](https://github.com/syncyomi/syncyomi/commit/18372960276536e61d930e160c55571bc8421350))
* bump the npm-minor-patch group in /web with 6 updates ([#291](https://github.com/syncyomi/syncyomi/issues/291)) ([12ffaa5](https://github.com/syncyomi/syncyomi/commit/12ffaa5ca9af94d35c143419cd6057a4cc217c8d))

## [1.7.0](https://github.com/syncyomi/syncyomi/compare/v1.6.0...v1.7.0) (2026-10-12)


### New Features

* **sync:** chapter tombstones for protocol v2 ([#279](https://github.com/syncyomi/syncyomi/issues/279)) ([5497b3f](https://github.com/syncyomi/syncyomi/commit/5497b3fba0a06e694f85eae0583654a7db674765))


### Other Changes

* **e2e:** build the streamed-upload Suwayomi branch on fork PRs ([#280](https://github.com/syncyomi/syncyomi/issues/280)) ([5c5c7d5](https://github.com/syncyomi/syncyomi/commit/5c5c7d589fb89e320945a421a4cdd18812dad643))


### Dependencies

* bump the gomod-minor-patch group with 2 updates ([#282](https://github.com/syncyomi/syncyomi/issues/282)) ([6872a6f](https://github.com/syncyomi/syncyomi/commit/6872a6f7ea59526cc69993c565b4ed231b379bb3))
* bump the npm-minor-patch group in /web with 8 updates ([#283](https://github.com/syncyomi/syncyomi/issues/283)) ([ed9c188](https://github.com/syncyomi/syncyomi/commit/ed9c1880d3bb9500f8dcf8ebab7f44cd52ed44fd))

## [1.6.0](https://github.com/syncyomi/syncyomi/compare/v1.5.8...v1.6.0) (2026-10-10)


### New Features

* **notification:** add a custom webhook notification type ([#278](https://github.com/syncyomi/syncyomi/issues/278)) ([c96f05e](https://github.com/syncyomi/syncyomi/commit/c96f05ef815d6aaa9d66cb99721604f0f6b3a406))


### Bug Fixes

* **config:** generate the session secret when missing or placeholder ([#277](https://github.com/syncyomi/syncyomi/issues/277)) ([9a582f6](https://github.com/syncyomi/syncyomi/commit/9a582f6576fa5c6409c6cd52416d95fd17ee6ae4))
* **e2e:** register the pinned emulator with avdmanager ([#273](https://github.com/syncyomi/syncyomi/issues/273)) ([90e2450](https://github.com/syncyomi/syncyomi/commit/90e24506044af0b4a58c0cb4c7150188a6e3efd0))
* patch CVE-2026-78669, CVE-2026-78667 and CVE-2026-97031 ([#274](https://github.com/syncyomi/syncyomi/issues/274)) ([d91b697](https://github.com/syncyomi/syncyomi/commit/d91b697e1f2be332021f2bdebfc6025177c8f86e))


### Other Changes

* add govulncheck and a daily Trivy scan of the published image ([#275](https://github.com/syncyomi/syncyomi/issues/275)) ([51d38b1](https://github.com/syncyomi/syncyomi/commit/51d38b19d50ead70046179ab832a2643f68685b6))


### Dependencies

* bump modernc.org/sqlite ([#268](https://github.com/syncyomi/syncyomi/issues/268)) ([ffa7580](https://github.com/syncyomi/syncyomi/commit/ffa7580be9889c761f7f5f9d2e0d63e2aa9fc9bb))
* bump modernc.org/sqlite ([#269](https://github.com/syncyomi/syncyomi/issues/269)) ([4d8e84b](https://github.com/syncyomi/syncyomi/commit/4d8e84b1b4b30da2dc837e40b4e8a484118dfa0d))
* bump the npm-minor-patch group in /web with 3 updates ([#272](https://github.com/syncyomi/syncyomi/issues/272)) ([bed361f](https://github.com/syncyomi/syncyomi/commit/bed361f952a87adc17f0c67f1e8d6b4fadfa923b))
* bump the npm-minor-patch group in /web with 7 updates ([#266](https://github.com/syncyomi/syncyomi/issues/266)) ([5a36e68](https://github.com/syncyomi/syncyomi/commit/5a36e682fa12f5a8338e9e6e5a28289d24ef390d))
* bump the npm-minor-patch group in /web with 8 updates ([#271](https://github.com/syncyomi/syncyomi/issues/271)) ([fee597e](https://github.com/syncyomi/syncyomi/commit/fee597e9e07f006fb97badd7b06bdbfea42245bd))

## [1.5.8](https://github.com/syncyomi/syncyomi/compare/v1.5.7...v1.5.8) (2026-09-27)


### Tests

* **e2e:** recover from and report an emulator losing its network ([#264](https://github.com/syncyomi/syncyomi/issues/264)) ([f21e846](https://github.com/syncyomi/syncyomi/commit/f21e84679a9f30ad14fc5bc2b53be6135209abf5))

## [1.5.7](https://github.com/syncyomi/syncyomi/compare/v1.5.6...v1.5.7) (2026-09-24)


### Tests

* **e2e:** cover a large library through Suwayomi under a small heap ([#262](https://github.com/syncyomi/syncyomi/issues/262)) ([b7aaf53](https://github.com/syncyomi/syncyomi/commit/b7aaf531df4207da63d1704c47ce5de37616b409))
* **e2e:** cover a streamed large library and a device's first push ([#261](https://github.com/syncyomi/syncyomi/issues/261)) ([5cae083](https://github.com/syncyomi/syncyomi/commit/5cae083e6d69db9afc66aa7220760dd212dfd31a))


### Dependencies

* bump @tanstack/vue-query in /web in the npm-minor-patch group ([#263](https://github.com/syncyomi/syncyomi/issues/263)) ([2dc26ce](https://github.com/syncyomi/syncyomi/commit/2dc26cedeb54e588e7a0f9e0e4484c00f8ec5c11))
* bump docker/setup-buildx-action from 4.4.0 to 4.4.1 ([#257](https://github.com/syncyomi/syncyomi/issues/257)) ([7708fc4](https://github.com/syncyomi/syncyomi/commit/7708fc492e532faa89e9a7202b08cf5e07402662))
* bump github.com/dustin/go-humanize in the gomod-minor-patch group ([#256](https://github.com/syncyomi/syncyomi/issues/256)) ([6ea32a5](https://github.com/syncyomi/syncyomi/commit/6ea32a5544eebdc3ef309f9c77dbb8b7d770f9be))
* bump the npm-minor-patch group in /web with 6 updates ([#258](https://github.com/syncyomi/syncyomi/issues/258)) ([5f88075](https://github.com/syncyomi/syncyomi/commit/5f88075570712ec4a3798aa8791e88444d8377cc))

## [1.5.6](https://github.com/syncyomi/syncyomi/compare/v1.5.5...v1.5.6) (2026-09-19)


### Bug Fixes

* **e2e:** stop Maestro pulling the APK on launchApp ([#255](https://github.com/syncyomi/syncyomi/issues/255)) ([e92593d](https://github.com/syncyomi/syncyomi/commit/e92593d9caed79e1661c7319afcb67b7857420b5))


### Dependencies

* bump @vitejs/plugin-vue in /web in the npm-minor-patch group ([#249](https://github.com/syncyomi/syncyomi/issues/249)) ([1cd52d3](https://github.com/syncyomi/syncyomi/commit/1cd52d35975ac83a3b2b424897530b051ef0630f))
* bump docker/setup-buildx-action from 4.3.0 to 4.4.0 ([#253](https://github.com/syncyomi/syncyomi/issues/253)) ([37ab6fe](https://github.com/syncyomi/syncyomi/commit/37ab6fea682bc48e10d780472f984eeced6bf882))
* bump docker/setup-qemu-action from 4.3.0 to 4.4.0 ([#252](https://github.com/syncyomi/syncyomi/issues/252)) ([d1313c9](https://github.com/syncyomi/syncyomi/commit/d1313c934d86af3a85eb42f640a135f39003c972))
* bump modernc.org/sqlite in the gomod-minor-patch group ([#251](https://github.com/syncyomi/syncyomi/issues/251)) ([c8cbb21](https://github.com/syncyomi/syncyomi/commit/c8cbb219c64363fbef40bafd5b675a9242e86996))
* bump the npm-minor-patch group in /web with 2 updates ([#254](https://github.com/syncyomi/syncyomi/issues/254)) ([f3db9b8](https://github.com/syncyomi/syncyomi/commit/f3db9b812979ce39303354cff133a62b8e5d513b))

## [1.5.5](https://github.com/syncyomi/syncyomi/compare/v1.5.4...v1.5.5) (2026-09-15)


### Tests

* **e2e:** survive adb transport drops in Maestro flows ([#248](https://github.com/syncyomi/syncyomi/issues/248)) ([c3de471](https://github.com/syncyomi/syncyomi/commit/c3de4719efa46503e2e416491ee4368eec4a032c))


### Dependencies

* bump golang.org/x/crypto in the gomod-minor-patch group ([#246](https://github.com/syncyomi/syncyomi/issues/246)) ([bd31c62](https://github.com/syncyomi/syncyomi/commit/bd31c62cbf035f65edbbc3de8bf0f7b11c60440d))
* bump the npm-minor-patch group in /web with 2 updates ([#244](https://github.com/syncyomi/syncyomi/issues/244)) ([7686e8b](https://github.com/syncyomi/syncyomi/commit/7686e8b88ba4facddc9a8e19024458a3cb63b00e))
* bump the npm-minor-patch group in /web with 4 updates ([#247](https://github.com/syncyomi/syncyomi/issues/247)) ([2b98b2b](https://github.com/syncyomi/syncyomi/commit/2b98b2b5b4b4c3ea0da06245a75cca4f023834d5))

## [1.5.4](https://github.com/syncyomi/syncyomi/compare/v1.5.3...v1.5.4) (2026-09-10)


### Bug Fixes

* **sync:** answer v1 requests without waiting for the bookkeeping writes ([#240](https://github.com/syncyomi/syncyomi/issues/240)) ([8372ab7](https://github.com/syncyomi/syncyomi/commit/8372ab7e07c547ba900e1c3620edd4d7ea285ec8))
* **sync:** don't rewrite the store when a restore echoes back ([#242](https://github.com/syncyomi/syncyomi/issues/242)) ([eafa5b6](https://github.com/syncyomi/syncyomi/commit/eafa5b6b83933c587c9bcd2019148274ebc9e9e9))


### Other Changes

* retry Gradle builds and move Docker layer cache to ghcr ([#239](https://github.com/syncyomi/syncyomi/issues/239)) ([b94186d](https://github.com/syncyomi/syncyomi/commit/b94186d60ab139a058eb1de4487f3d0f6f573a9a))


### Tests

* **e2e:** keep Maestro debug output in failure artifacts ([#243](https://github.com/syncyomi/syncyomi/issues/243)) ([60fdcb8](https://github.com/syncyomi/syncyomi/commit/60fdcb8f27f76cee40841cda44707746ab1b0f41))

## [1.5.3](https://github.com/syncyomi/syncyomi/compare/v1.5.2...v1.5.3) (2026-09-09)


### Other Changes

* **e2e:** drop dispatch input defaults so repo variables apply ([#236](https://github.com/syncyomi/syncyomi/issues/236)) ([e901f29](https://github.com/syncyomi/syncyomi/commit/e901f29c937518bf9b22201897272200a11f2be2))


### Dependencies

* bump eslint-plugin-vue in /web in the npm-minor-patch group ([#238](https://github.com/syncyomi/syncyomi/issues/238)) ([66fdc83](https://github.com/syncyomi/syncyomi/commit/66fdc831fb301bc3fc4a01d6ada3b619b98ae253))
* bump golang.org/x/crypto in the gomod-minor-patch group ([#232](https://github.com/syncyomi/syncyomi/issues/232)) ([8477416](https://github.com/syncyomi/syncyomi/commit/8477416326fbaa945f3e67e07d23a8f76d3dc348))
* bump golang.org/x/sync in the gomod-minor-patch group ([#237](https://github.com/syncyomi/syncyomi/issues/237)) ([280d837](https://github.com/syncyomi/syncyomi/commit/280d83708df9b9656a688f7171925ccb37936f8b))
* bump the npm-minor-patch group in /web with 5 updates ([#233](https://github.com/syncyomi/syncyomi/issues/233)) ([e463953](https://github.com/syncyomi/syncyomi/commit/e4639536bfa836531b97e0c811278e58ae090954))
* bump vitest from 4.1.11 to 5.0.0 in /web ([#234](https://github.com/syncyomi/syncyomi/issues/234)) ([3f37508](https://github.com/syncyomi/syncyomi/commit/3f37508b5345665a76965fbe18fe00c543ae5579))

## [1.5.2](https://github.com/syncyomi/syncyomi/compare/v1.5.1...v1.5.2) (2026-09-04)


### Bug Fixes

* **sync:** answer v1 uploads before importing them into the item store ([#226](https://github.com/syncyomi/syncyomi/issues/226)) ([2bf2c7f](https://github.com/syncyomi/syncyomi/commit/2bf2c7f9ccc4b139857d2176a39a0db2d6a2affa))


### Other Changes

* **e2e:** cache upstream binaries by commit and shard the suite ([eb827c1](https://github.com/syncyomi/syncyomi/commit/eb827c16928539af3a9aabf131888e284b34f26c))
* require every check and auto-merge dependabot updates ([#230](https://github.com/syncyomi/syncyomi/issues/230)) ([f134994](https://github.com/syncyomi/syncyomi/commit/f1349946f85d9fd82c7666e0d386bf03957730f1))


### Documentation

* **e2e:** describe the sharded CI run ([436a060](https://github.com/syncyomi/syncyomi/commit/436a06011236bdbc9bb3441812643719f9e91035))


### Dependencies

* bump actions/setup-java from 5 to 6 ([#222](https://github.com/syncyomi/syncyomi/issues/222)) ([44f2d69](https://github.com/syncyomi/syncyomi/commit/44f2d69adf08d408a34881609e6ee8a164adfecb))
* bump docker/setup-qemu-action from 4.2.0 to 4.3.0 ([#228](https://github.com/syncyomi/syncyomi/issues/228)) ([95ce7e4](https://github.com/syncyomi/syncyomi/commit/95ce7e4a671e1aff3050d7945e75c4ec4020029c))
* bump gradle/actions from 5 to 6 ([#223](https://github.com/syncyomi/syncyomi/issues/223)) ([b47a9a0](https://github.com/syncyomi/syncyomi/commit/b47a9a049339bb501c0e359bb7d98c7e7e96e820))
* bump modernc.org/sqlite in the gomod-minor-patch group ([#227](https://github.com/syncyomi/syncyomi/issues/227)) ([6554b01](https://github.com/syncyomi/syncyomi/commit/6554b01ecb06d4082aff4085c34af26183a2608e))
* bump the npm-minor-patch group in /web with 4 updates ([#229](https://github.com/syncyomi/syncyomi/issues/229)) ([67a7275](https://github.com/syncyomi/syncyomi/commit/67a7275d7885173b06a700dac612db32bc768665))

## [1.5.1](https://github.com/syncyomi/syncyomi/compare/v1.5.0...v1.5.1) (2026-09-01)


### Bug Fixes

* restore v1 protocol compatibility with blob-echo semantics ([#221](https://github.com/syncyomi/syncyomi/issues/221)) ([a98f59c](https://github.com/syncyomi/syncyomi/commit/a98f59c2aa833fc796c50ffbcd060f9bf3da37cb))


### Tests

* **e2e:** cover Suwayomi send-side category wire orders in S14 ([#218](https://github.com/syncyomi/syncyomi/issues/218)) ([a7144b9](https://github.com/syncyomi/syncyomi/commit/a7144b938d2e98fc7528e56640baf5129ca003f3))

## [1.5.0](https://github.com/syncyomi/syncyomi/compare/v1.4.0...v1.5.0) (2026-09-01)


### New Features

* **e2e:** category, Suwayomi and cross-platform sync scenarios plus CI ([#215](https://github.com/syncyomi/syncyomi/issues/215)) ([aab49e1](https://github.com/syncyomi/syncyomi/commit/aab49e1c477285d5f07ca1fc55afc5f99b06beb9))


### Dependencies

* bump happy-dom in /web in the npm-minor-patch group ([#216](https://github.com/syncyomi/syncyomi/issues/216)) ([b812172](https://github.com/syncyomi/syncyomi/commit/b812172156ebbe7cdbdf0cdbe83fd7896e67020e))

## [1.4.0](https://github.com/syncyomi/syncyomi/compare/v1.3.0...v1.4.0) (2026-08-31)


### New Features

* **e2e:** add end-to-end sync test suite ([#214](https://github.com/syncyomi/syncyomi/issues/214)) ([c887ac3](https://github.com/syncyomi/syncyomi/commit/c887ac355f7a81c225de0e6241ffc18ba5d47170))


### Bug Fixes

* **db:** store sync timestamps in UTC ([#211](https://github.com/syncyomi/syncyomi/issues/211)) ([7cd9f18](https://github.com/syncyomi/syncyomi/commit/7cd9f181124b285d51188bf8925e55d2f004a3e6))
* **web:** show sync key details as tables ([#210](https://github.com/syncyomi/syncyomi/issues/210)) ([68e39db](https://github.com/syncyomi/syncyomi/commit/68e39db51d9e5ca2140707332bacac7822176793))


### Dependencies

* bump the npm-minor-patch group in /web with 7 updates ([#213](https://github.com/syncyomi/syncyomi/issues/213)) ([3638a7b](https://github.com/syncyomi/syncyomi/commit/3638a7b166ce0c148bff12fc56127ccaa23b2074))

## [1.3.0](https://github.com/syncyomi/syncyomi/compare/v1.2.0...v1.3.0) (2026-08-30)


### New Features

* **sync:** merge uploads server-side and add protocol v2 ([#207](https://github.com/syncyomi/syncyomi/issues/207)) ([e00f61f](https://github.com/syncyomi/syncyomi/commit/e00f61f2aff427f7cf3d7ac154f4a9032e4d2271))


### Bug Fixes

* **docker:** corepack is dropped from node:26-alpine ([#205](https://github.com/syncyomi/syncyomi/issues/205)) ([3e500c9](https://github.com/syncyomi/syncyomi/commit/3e500c938d0fdb17e032ef3ada359681670ca1a5))
* **sync:** dedupe repeated keys before writing a merge ([#209](https://github.com/syncyomi/syncyomi/issues/209)) ([044b43d](https://github.com/syncyomi/syncyomi/commit/044b43dccf6d07e3c6e6ec46e19aaaf86244419c))

## [1.2.0](https://github.com/syncyomi/syncyomi/compare/v1.1.14...v1.2.0) (2026-08-29)


### New Features

* **sync:** keep sync history and track devices per api key ([#202](https://github.com/syncyomi/syncyomi/issues/202)) ([e8e82b1](https://github.com/syncyomi/syncyomi/commit/e8e82b13709f204ec569c2ef7390913d1f42d277))


### Bug Fixes

* **docker:** build web with devDependencies and pinned toolchain ([#190](https://github.com/syncyomi/syncyomi/issues/190)) ([7a96a74](https://github.com/syncyomi/syncyomi/commit/7a96a7483a43f4e0f60628659aabc92a08ad8224))
* **sync:** harden sync data store and upload handling ([#201](https://github.com/syncyomi/syncyomi/issues/201)) ([708aaca](https://github.com/syncyomi/syncyomi/commit/708aacac2503756669b3618bbe07eac01bf131ff))


### Other Changes

* drop master from release workflow triggers ([#188](https://github.com/syncyomi/syncyomi/issues/188)) ([a834ac0](https://github.com/syncyomi/syncyomi/commit/a834ac0b5da5693d2830ee16dcfe78bd3e587def))


### Documentation

* add architecture, api, operations and development guides ([#203](https://github.com/syncyomi/syncyomi/issues/203)) ([2b0b55f](https://github.com/syncyomi/syncyomi/commit/2b0b55fd84d7a93ee14dff8b6fbcf80225fe679a))


### Dependencies

* bump @tanstack/vue-query in /web in the npm-minor-patch group ([#198](https://github.com/syncyomi/syncyomi/issues/198)) ([1e95a66](https://github.com/syncyomi/syncyomi/commit/1e95a66a644d94de26b1034dd845a379d642d8b2))
* bump @tanstack/vue-query in /web in the npm-minor-patch group ([#199](https://github.com/syncyomi/syncyomi/issues/199)) ([21c6acd](https://github.com/syncyomi/syncyomi/commit/21c6acd905838d4416158fb56e160e7b03b401b1))
* bump docker/login-action from 4 to 4.5.2 ([#178](https://github.com/syncyomi/syncyomi/issues/178)) ([155a436](https://github.com/syncyomi/syncyomi/commit/155a4367899d1cc7246e20d2bb54acd8378501db))
* bump docker/login-action from 4.5.2 to 4.6.0 ([#179](https://github.com/syncyomi/syncyomi/issues/179)) ([dadd171](https://github.com/syncyomi/syncyomi/commit/dadd17196547e9aba68ec7cc61506967a6b1ba6b))
* bump docker/setup-buildx-action from 4.2.0 to 4.3.0 ([#192](https://github.com/syncyomi/syncyomi/issues/192)) ([02faaf6](https://github.com/syncyomi/syncyomi/commit/02faaf6553c10be6a202087cf656267e8655c1e0))
* bump eslint-plugin-vue in /web in the npm-minor-patch group ([#171](https://github.com/syncyomi/syncyomi/issues/171)) ([3566d63](https://github.com/syncyomi/syncyomi/commit/3566d63da237f89e5eb4adc46647acbe941eb2c3))
* bump globals in /web in the npm-minor-patch group ([#182](https://github.com/syncyomi/syncyomi/issues/182)) ([7a9e387](https://github.com/syncyomi/syncyomi/commit/7a9e38758eb569a14185453b240b2645876bdd9a))
* bump globals in /web in the npm-minor-patch group ([#186](https://github.com/syncyomi/syncyomi/issues/186)) ([b61cf32](https://github.com/syncyomi/syncyomi/commit/b61cf32eb033b40f3e4040b8955e3b012f379241))
* bump golang from 1.26-alpine3.23 to 1.27-alpine3.23 ([#195](https://github.com/syncyomi/syncyomi/issues/195)) ([63866f8](https://github.com/syncyomi/syncyomi/commit/63866f8bd771eedafc8a8f47679c78d1769abd0c))
* bump golang.org/x/crypto in the gomod-minor-patch group ([#185](https://github.com/syncyomi/syncyomi/issues/185)) ([52e85ab](https://github.com/syncyomi/syncyomi/commit/52e85ab1ae496841efad9cc47d8d4f1f0b33d870))
* bump modernc.org/sqlite in the gomod-minor-patch group ([#176](https://github.com/syncyomi/syncyomi/issues/176)) ([de660ea](https://github.com/syncyomi/syncyomi/commit/de660eac8fde25a7da29fe624982f9c6351f4f05))
* bump modernc.org/sqlite in the gomod-minor-patch group ([#183](https://github.com/syncyomi/syncyomi/issues/183)) ([e62214a](https://github.com/syncyomi/syncyomi/commit/e62214aa06c05ba4e79b7310b73eb7b8c40535d7))
* bump node from 24-alpine to 26-alpine ([#191](https://github.com/syncyomi/syncyomi/issues/191)) ([0026301](https://github.com/syncyomi/syncyomi/commit/0026301c662d1674fc62b8716dcd83186f1410f7))
* bump the gomod-minor-patch group with 2 updates ([#196](https://github.com/syncyomi/syncyomi/issues/196)) ([0143276](https://github.com/syncyomi/syncyomi/commit/014327637cb740fdbc5d5181f98b844a7f693e9c))
* bump the npm-minor-patch group across 1 directory with 2 updates ([#194](https://github.com/syncyomi/syncyomi/issues/194)) ([12b3fa6](https://github.com/syncyomi/syncyomi/commit/12b3fa67ca57ac6cad0a98e41ac3d8fbb40b631d))
* bump the npm-minor-patch group across 1 directory with 8 updates ([#177](https://github.com/syncyomi/syncyomi/issues/177)) ([278d4a7](https://github.com/syncyomi/syncyomi/commit/278d4a791fdb236b7394355607c63d9f586aee39))
* bump the npm-minor-patch group in /web with 3 updates ([#173](https://github.com/syncyomi/syncyomi/issues/173)) ([ed06de2](https://github.com/syncyomi/syncyomi/commit/ed06de2368d85e3696c27967dd540a14aa40f56e))
* bump the npm-minor-patch group in /web with 3 updates ([#187](https://github.com/syncyomi/syncyomi/issues/187)) ([89d20ee](https://github.com/syncyomi/syncyomi/commit/89d20ee72540f3a8fa66884e406ae2467428b1e4))
* bump the npm-minor-patch group in /web with 3 updates ([#200](https://github.com/syncyomi/syncyomi/issues/200)) ([3dc4bf8](https://github.com/syncyomi/syncyomi/commit/3dc4bf89f15a3d41899b5374b45052b59212da4d))
* bump the npm-minor-patch group in /web with 5 updates ([#180](https://github.com/syncyomi/syncyomi/issues/180)) ([835c83a](https://github.com/syncyomi/syncyomi/commit/835c83a7def8c1402fa12bb6642f15a9b3461992))
* bump the npm-minor-patch group in /web with 5 updates ([#197](https://github.com/syncyomi/syncyomi/issues/197)) ([0adc3fe](https://github.com/syncyomi/syncyomi/commit/0adc3fe2423567c9adfe65673aed057a0b14a3f1))
* bump the npm-minor-patch group in /web with 7 updates ([#184](https://github.com/syncyomi/syncyomi/issues/184)) ([65d4579](https://github.com/syncyomi/syncyomi/commit/65d45799a4099430653e4c2143a396136be055f1))
* bump vue-tsc in /web in the npm-minor-patch group ([#189](https://github.com/syncyomi/syncyomi/issues/189)) ([f053771](https://github.com/syncyomi/syncyomi/commit/f053771f1d5b4e567afe53b4794fa1b822c98070))

## [1.1.14](https://github.com/syncyomi/syncyomi/compare/v1.1.13...v1.1.14) (2026-07-22)


### Other Changes

* **deps:** configure dependency groups for go and npm minor/patch updates ([#168](https://github.com/syncyomi/syncyomi/issues/168)) ([7cfbc5d](https://github.com/syncyomi/syncyomi/commit/7cfbc5da0f431f476c89c7f8293d8daa55ba15c1))


### Tests

* add e2e frontend test ([#154](https://github.com/syncyomi/syncyomi/issues/154)) ([2ae1466](https://github.com/syncyomi/syncyomi/commit/2ae146628ba495242771132d8b554e5493b3509d))


### Dependencies

* bump @tanstack/vue-query from 5.92.9 to 5.101.2 in /web ([#161](https://github.com/syncyomi/syncyomi/issues/161)) ([9734c99](https://github.com/syncyomi/syncyomi/commit/9734c9945f7f6f0693f1487e941432ac0506e035))
* bump @vitejs/plugin-vue from 6.0.7 to 6.0.8 in /web ([#160](https://github.com/syncyomi/syncyomi/issues/160)) ([ba45a30](https://github.com/syncyomi/syncyomi/commit/ba45a30b7331fd7f978c134d4b216866bc81c8b3))
* bump actions/cache from 4 to 6 ([#156](https://github.com/syncyomi/syncyomi/issues/156)) ([08e6047](https://github.com/syncyomi/syncyomi/commit/08e60473091fb5ff9a51d0d713003588a25a25c0))
* bump modernc.org/sqlite from 1.53.0 to 1.54.0 ([#162](https://github.com/syncyomi/syncyomi/issues/162)) ([a9e173c](https://github.com/syncyomi/syncyomi/commit/a9e173caf8a57b9c236bd3c5357cb2888efc8810))
* bump pinia from 3.0.4 to 4.0.2 in /web ([#167](https://github.com/syncyomi/syncyomi/issues/167)) ([d75899a](https://github.com/syncyomi/syncyomi/commit/d75899a01f044cc629dd001aa918dc4eb35ca37c))
* bump postcss from 8.5.18 to 8.5.19 in /web ([#165](https://github.com/syncyomi/syncyomi/issues/165)) ([a377cb8](https://github.com/syncyomi/syncyomi/commit/a377cb88c8c05aac9fd0afa8f0a1e3e731adb438))
* bump prettier from 3.1.1 to 3.9.5 in /web ([#157](https://github.com/syncyomi/syncyomi/issues/157)) ([87ce066](https://github.com/syncyomi/syncyomi/commit/87ce066f333642892ea9198f758de18b4e2a4887))
* bump tailwindcss from 4.3.2 to 4.3.3 in /web ([#164](https://github.com/syncyomi/syncyomi/issues/164)) ([59da3a0](https://github.com/syncyomi/syncyomi/commit/59da3a0e9277774f913f7a18758a72c4522fdce9))
* bump the npm-minor-patch group in /web with 3 updates ([#169](https://github.com/syncyomi/syncyomi/issues/169)) ([dd14d84](https://github.com/syncyomi/syncyomi/commit/dd14d8441d54540752a9827fd4f353176920bc30))
* bump vue from 3.5.39 to 3.5.40 in /web ([#166](https://github.com/syncyomi/syncyomi/issues/166)) ([9ad51bd](https://github.com/syncyomi/syncyomi/commit/9ad51bd0a0e62f1e077424402882641efd2a134d))
* bump vue-router from 5.1.0 to 5.2.0 in /web ([#163](https://github.com/syncyomi/syncyomi/issues/163)) ([d2837ce](https://github.com/syncyomi/syncyomi/commit/d2837ce23402804ef2f94a726a166c438f747d1f))
* bump vuetify from 4.1.4 to 4.1.5 in /web ([#159](https://github.com/syncyomi/syncyomi/issues/159)) ([83e54c8](https://github.com/syncyomi/syncyomi/commit/83e54c8ad2fae379e9d63edd902cd503e8ac072a))

## [1.1.13](https://github.com/syncyomi/syncyomi/compare/v1.1.12...v1.1.13) (2026-07-16)


### Bug Fixes

* login issue over non https ([#153](https://github.com/syncyomi/syncyomi/issues/153)) ([2c05671](https://github.com/syncyomi/syncyomi/commit/2c05671be77206a1ebb51de961595228c059725f))
* vuetify and frontend ([#152](https://github.com/syncyomi/syncyomi/issues/152)) ([f38abc9](https://github.com/syncyomi/syncyomi/commit/f38abc9d5dc56b6c9782eb895213ce6977d3f00b))


### Dependencies

* bump @fortawesome/fontawesome-free from 6.7.2 to 7.3.0 in /web ([#145](https://github.com/syncyomi/syncyomi/issues/145)) ([01e9e75](https://github.com/syncyomi/syncyomi/commit/01e9e755fe1b24c72b509a9a794ee283a359fd98))
* bump @fortawesome/free-regular-svg-icons in /web ([#146](https://github.com/syncyomi/syncyomi/issues/146)) ([153e74e](https://github.com/syncyomi/syncyomi/commit/153e74e3be9455c9982f9acf39aff18c6bf6e448))
* bump @fortawesome/free-solid-svg-icons from 6.7.2 to 7.3.0 in /web ([#147](https://github.com/syncyomi/syncyomi/issues/147)) ([ed290d7](https://github.com/syncyomi/syncyomi/commit/ed290d70cccd2472cc73aa50b0bfc14cb355c956))
* bump actions/setup-go from 6 to 7 ([#151](https://github.com/syncyomi/syncyomi/issues/151)) ([a0e5e3d](https://github.com/syncyomi/syncyomi/commit/a0e5e3d2291244983f5aaed841135bf3242348f8))
* bump actions/setup-node from 6 to 7 ([#144](https://github.com/syncyomi/syncyomi/issues/144)) ([d12c5f1](https://github.com/syncyomi/syncyomi/commit/d12c5f1bb59d6b103e6420ca4b33c0ebca239fbc))
* bump eslint-plugin-vue from 9.33.0 to 10.9.2 in /web ([#149](https://github.com/syncyomi/syncyomi/issues/149)) ([5e675bd](https://github.com/syncyomi/syncyomi/commit/5e675bd115fb19168d8f0a65fe08f7acdf5752a8))
* bump vite from 8.1.3 to 8.1.4 in /web ([#148](https://github.com/syncyomi/syncyomi/issues/148)) ([eb538e7](https://github.com/syncyomi/syncyomi/commit/eb538e78b06bba0fb85ef336f03a91a7371c0efd))

## [1.1.12](https://github.com/syncyomi/syncyomi/compare/v1.1.11...v1.1.12) (2026-07-14)


### Bug Fixes

* **build:** pnpm lockfile mismatch ([#143](https://github.com/syncyomi/syncyomi/issues/143)) ([27dc7f8](https://github.com/syncyomi/syncyomi/commit/27dc7f8de06a05d6b1122fad9ae3a21e8248b7ee))
* go build failing and add minimumAge for pnpm ([#141](https://github.com/syncyomi/syncyomi/issues/141)) ([c60a19f](https://github.com/syncyomi/syncyomi/commit/c60a19f6f64c1a66e651da775b56ee9e51f311d7))


### Dependencies

* bump @vue/eslint-config-typescript from 12.0.0 to 14.9.0 in /web ([#139](https://github.com/syncyomi/syncyomi/issues/139)) ([af789bf](https://github.com/syncyomi/syncyomi/commit/af789bf862eb875945a4d68698d1fa4aab2187ed))
* bump eslint from 10.6.0 to 10.7.0 in /web ([#137](https://github.com/syncyomi/syncyomi/issues/137)) ([cb7b04a](https://github.com/syncyomi/syncyomi/commit/cb7b04a45ac3dfe9e4278dec50d30ce4210611e9))
* bump eslint-plugin-vue from 9.33.0 to 10.9.2 in /web ([#138](https://github.com/syncyomi/syncyomi/issues/138)) ([ce07320](https://github.com/syncyomi/syncyomi/commit/ce07320befab1bfecb9eb1ccc7cc3599332b8b79))
* bump github.com/gorilla/sessions from 1.2.1 to 1.4.0 ([#133](https://github.com/syncyomi/syncyomi/issues/133)) ([94b0ddb](https://github.com/syncyomi/syncyomi/commit/94b0ddb8fea48db18ea30c641357986e89e1721a))
* bump github.com/rs/cors from 1.8.3 to 1.11.1 ([#131](https://github.com/syncyomi/syncyomi/issues/131)) ([334eff3](https://github.com/syncyomi/syncyomi/commit/334eff35776fb07e5d553144030aca977fcf46af))
* bump github.com/spf13/pflag from 1.0.5 to 1.0.10 ([#134](https://github.com/syncyomi/syncyomi/issues/134)) ([6834857](https://github.com/syncyomi/syncyomi/commit/6834857d1157e0fbfaf180b59dec864f58b4d878))
* bump github.com/spf13/viper from 1.15.0 to 1.21.0 ([#132](https://github.com/syncyomi/syncyomi/issues/132)) ([5b88958](https://github.com/syncyomi/syncyomi/commit/5b88958e093f8f5fdb6f2c2d83a4f57a2dabee15))
* bump postcss from 8.5.6 to 8.5.18 in /web ([#135](https://github.com/syncyomi/syncyomi/issues/135)) ([fb9dc6f](https://github.com/syncyomi/syncyomi/commit/fb9dc6fbda9900d672372553166dbb1ab6b8686e))
* bump vue-router from 4.6.4 to 5.1.0 in /web ([#136](https://github.com/syncyomi/syncyomi/issues/136)) ([d81b13b](https://github.com/syncyomi/syncyomi/commit/d81b13baa345cc74bcf378488e4bb48aed63a571))

## [1.1.11](https://github.com/syncyomi/syncyomi/compare/v1.1.10...v1.1.11) (2026-07-10)


### Dependencies

* bump @types/node from 20.19.35 to 26.1.1 in /web ([#127](https://github.com/syncyomi/syncyomi/issues/127)) ([5969cdf](https://github.com/syncyomi/syncyomi/commit/5969cdfd3a96e814893a7df87d45f6a3ef4b8e86))
* bump date-fns from 3.6.0 to 4.4.0 in /web ([#129](https://github.com/syncyomi/syncyomi/issues/129)) ([ed40229](https://github.com/syncyomi/syncyomi/commit/ed4022904209200db62355d1893f0e197fa4ac25))
* bump eslint from 8.57.1 to 10.6.0 in /web ([#128](https://github.com/syncyomi/syncyomi/issues/128)) ([d8a85a7](https://github.com/syncyomi/syncyomi/commit/d8a85a7b515f8ef40cf5f02ab1d1baf5b549e0da))
* bump github.com/go-chi/chi/v5 from 5.0.8 to 5.3.1 ([#125](https://github.com/syncyomi/syncyomi/issues/125)) ([07f2d74](https://github.com/syncyomi/syncyomi/commit/07f2d746ffcfee7f398e2ca219f684f339998596))
* bump github.com/go-chi/render from 1.0.2 to 1.0.3 ([#123](https://github.com/syncyomi/syncyomi/issues/123)) ([e421fdc](https://github.com/syncyomi/syncyomi/commit/e421fdc96dd18d8beddf684d0b624d5ab94ee0d0))
* bump github.com/hashicorp/go-version from 1.6.0 to 1.9.0 ([#120](https://github.com/syncyomi/syncyomi/issues/120)) ([c8e5aae](https://github.com/syncyomi/syncyomi/commit/c8e5aae95a1055ea7692d96a2a0216a79f8f292a))
* bump github.com/rs/zerolog from 1.29.0 to 1.35.1 ([#122](https://github.com/syncyomi/syncyomi/issues/122)) ([81b1ca4](https://github.com/syncyomi/syncyomi/commit/81b1ca442cc93efb4340269ec2e16941e06c5a6e))
* bump golang from 1.25-alpine3.23 to 1.26-alpine3.23 ([#119](https://github.com/syncyomi/syncyomi/issues/119)) ([1b1e8c9](https://github.com/syncyomi/syncyomi/commit/1b1e8c942c7b3a68dfed22d83bac04d9b88692fa))
* bump googleapis/release-please-action from 4 to 5 ([#118](https://github.com/syncyomi/syncyomi/issues/118)) ([8fd8e18](https://github.com/syncyomi/syncyomi/commit/8fd8e188905d8064266c2ca8cad7dba79c9f6219))
* bump modernc.org/sqlite from 1.21.1 to 1.53.0 ([#121](https://github.com/syncyomi/syncyomi/issues/121)) ([13879f8](https://github.com/syncyomi/syncyomi/commit/13879f8d54354aec696c0d3b69541d3c32a84d90))
* bump qrcode.vue from 3.8.0 to 3.10.0 in /web ([#126](https://github.com/syncyomi/syncyomi/issues/126)) ([26ee015](https://github.com/syncyomi/syncyomi/commit/26ee015866a0a7cf3b4100d06dd8a5cb9ea73a98))
* bump vuetify from 3.12.1 to 4.1.4 in /web ([#124](https://github.com/syncyomi/syncyomi/issues/124)) ([b7f1811](https://github.com/syncyomi/syncyomi/commit/b7f1811a4d3730053a8405f938c6ba08af3538c6))

## [1.1.10](https://github.com/syncyomi/syncyomi/compare/v1.1.9...v1.1.10) (2026-07-10)


### Other Changes

* speed up docker builds and fix node 20 deprecations ([#116](https://github.com/syncyomi/syncyomi/issues/116)) ([47c14a1](https://github.com/syncyomi/syncyomi/commit/47c14a19ef168222c21012445807bbe1853bed00))

## [1.1.9](https://github.com/syncyomi/syncyomi/compare/v1.1.8...v1.1.9) (2026-07-10)


### Bug Fixes

* anchor release-please at 1.1.8 point via bootstrap-sha ([#112](https://github.com/syncyomi/syncyomi/issues/112)) ([ab503f3](https://github.com/syncyomi/syncyomi/commit/ab503f31b4fc7f364eb0d4afa3cc45c57e344514))
* bump CI Go toolchain to 1.26.5 for fsnotify v1.10 compatibility ([#105](https://github.com/syncyomi/syncyomi/issues/105)) ([5f88fe6](https://github.com/syncyomi/syncyomi/commit/5f88fe60859a6b2d9640ba216df63499d6b1b532))
* **ci:** wire release-please tags to GoReleaser and bump deprecated actions ([#106](https://github.com/syncyomi/syncyomi/issues/106)) ([3d2cf94](https://github.com/syncyomi/syncyomi/commit/3d2cf948e63469b6dc1f784e592afb0a7108cdbf))
* use last-release-sha so release-please anchors at 1.1.8 ([#114](https://github.com/syncyomi/syncyomi/issues/114)) ([b768e23](https://github.com/syncyomi/syncyomi/commit/b768e237857f7dae2c0317bcbe76883cce40808f))
* **web:** make Vite 8 build work and pin TypeScript to 6.0.3 ([#109](https://github.com/syncyomi/syncyomi/issues/109)) ([1dff8b0](https://github.com/syncyomi/syncyomi/commit/1dff8b0f557c7ab0da264e943c737cc517d8cf71))
* **web:** migrate PostCSS/Tailwind config for v4 ([f2f20a9](https://github.com/syncyomi/syncyomi/commit/f2f20a93293d4eca7fbb574d1ae4c03bb1a37663))


### Other Changes

* add dependabot and release automation ([#85](https://github.com/syncyomi/syncyomi/issues/85)) ([8da9fa8](https://github.com/syncyomi/syncyomi/commit/8da9fa8298c457316f44a27b9c0d90d94a181547))
* run release-please on develop instead of master ([#110](https://github.com/syncyomi/syncyomi/issues/110)) ([fa64710](https://github.com/syncyomi/syncyomi/commit/fa6471033404f5fe6a4eddad5c9ff2e5cbf63f48))


### Dependencies

* bump @fortawesome/free-brands-svg-icons in /web ([#103](https://github.com/syncyomi/syncyomi/issues/103)) ([4ae7124](https://github.com/syncyomi/syncyomi/commit/4ae71240a691ae13d624566a2ec2556372a01668))
* bump actions/download-artifact from 4 to 8 ([#90](https://github.com/syncyomi/syncyomi/issues/90)) ([434f361](https://github.com/syncyomi/syncyomi/commit/434f3613d25501760cab86f5c2b262e09b5e0203))
* bump actions/setup-go from 3 to 6 ([#87](https://github.com/syncyomi/syncyomi/issues/87)) ([3977b9a](https://github.com/syncyomi/syncyomi/commit/3977b9a55559131191eac3ac88a6423b104468cb))
* bump actions/setup-node from 4 to 6 ([#91](https://github.com/syncyomi/syncyomi/issues/91)) ([79c56c6](https://github.com/syncyomi/syncyomi/commit/79c56c6533f862c4973914c9411454b84de3cc62))
* bump alpine from 3.23 to 3.24 ([#89](https://github.com/syncyomi/syncyomi/issues/89)) ([fe41720](https://github.com/syncyomi/syncyomi/commit/fe41720c6910aaee57b6b0f8dba1beb5784e72a6))
* bump docker/setup-buildx-action from 3 to 4 ([#88](https://github.com/syncyomi/syncyomi/issues/88)) ([ff8847e](https://github.com/syncyomi/syncyomi/commit/ff8847ea6305a22334f9ec9bffdb37a20b95439f))
* bump docker/setup-qemu-action from 3 to 4 ([#92](https://github.com/syncyomi/syncyomi/issues/92)) ([713a32d](https://github.com/syncyomi/syncyomi/commit/713a32dae499db887a64966e035b818d50175980))
* bump github.com/fsnotify/fsnotify from 1.6.0 to 1.10.1 ([#93](https://github.com/syncyomi/syncyomi/issues/93)) ([bdf052c](https://github.com/syncyomi/syncyomi/commit/bdf052cbc623992c0e7215258ffac211e8ca96dc))
* bump github.com/google/uuid from 1.3.0 to 1.6.0 ([#97](https://github.com/syncyomi/syncyomi/issues/97)) ([d28e2ba](https://github.com/syncyomi/syncyomi/commit/d28e2ba69070b48b71ac1b40da7194c99bd56625))
* bump github.com/lib/pq from 1.10.7 to 1.12.3 ([#96](https://github.com/syncyomi/syncyomi/issues/96)) ([96398e6](https://github.com/syncyomi/syncyomi/commit/96398e6a1d84fd7a8705f39f7bee6b8307ac0931))
* bump github.com/stretchr/testify from 1.8.1 to 1.11.1 ([#95](https://github.com/syncyomi/syncyomi/issues/95)) ([91ba001](https://github.com/syncyomi/syncyomi/commit/91ba00187d948258ea6e460732aadf3855c18ea7))
* bump golang.org/x/crypto ([#98](https://github.com/syncyomi/syncyomi/issues/98)) ([ff93aeb](https://github.com/syncyomi/syncyomi/commit/ff93aeb7607e1b0ca0b6d4d93dbc835f3e5ba2f0))
* bump node from 20-alpine to 26-alpine ([#94](https://github.com/syncyomi/syncyomi/issues/94)) ([9a66ccb](https://github.com/syncyomi/syncyomi/commit/9a66ccbeb9940a083f8b4f71296ca8c247e546bc))
* bump pinia from 2.3.1 to 3.0.4 in /web ([#99](https://github.com/syncyomi/syncyomi/issues/99)) ([5dfabbd](https://github.com/syncyomi/syncyomi/commit/5dfabbdf99c893e8072f22909acd8b24a22fb747))
* bump tailwindcss from 3.4.19 to 4.3.2 in /web ([2bc3eec](https://github.com/syncyomi/syncyomi/commit/2bc3eec6317c79f8ad7785d282160079a12170bd))
* bump typescript from 5.9.3 to 7.0.2 in /web ([#100](https://github.com/syncyomi/syncyomi/issues/100)) ([de604c0](https://github.com/syncyomi/syncyomi/commit/de604c00f17a59e19b7d78dc3b6d1de7ace75010))
* bump vite from 5.4.21 to 8.1.4 in /web ([#101](https://github.com/syncyomi/syncyomi/issues/101)) ([8d04fee](https://github.com/syncyomi/syncyomi/commit/8d04fee5c9194bb16bcfd8055ca17edcd87aac90))
