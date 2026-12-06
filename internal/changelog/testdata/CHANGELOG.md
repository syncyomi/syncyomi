# Changelog

## [1.2.0](https://github.com/syncyomi/syncyomi/compare/v1.1.0...v1.2.0) (2026-08-29)


### New Features

* **sync:** keep sync history and track devices per api key ([#202](https://github.com/syncyomi/syncyomi/issues/202)) ([e8e82b1](https://github.com/syncyomi/syncyomi/commit/e8e82b13709f204ec569c2ef7390913d1f42d277))


### Bug Fixes

* login issue over non https. ([#153](https://github.com/syncyomi/syncyomi/issues/153)) ([2c05671](https://github.com/syncyomi/syncyomi/commit/2c05671be77206a1ebb51de961595228c059725f))
* **web:** migrate PostCSS/Tailwind config for v4 ([f2f20a9](https://github.com/syncyomi/syncyomi/commit/f2f20a93293d4eca7fbb574d1ae4c03bb1a37663))
* **e2e:** retry a repeatable adb command ([#367](https://github.com/syncyomi/syncyomi/issues/367)) ([e523c65](https://github.com/syncyomi/syncyomi/commit/e523c652eb651667fa5d529ce0d9e533ab229e99))


### Other Changes

* drop master from release workflow triggers ([#188](https://github.com/syncyomi/syncyomi/issues/188)) ([a834ac0](https://github.com/syncyomi/syncyomi/commit/a834ac0b5da5693d2830ee16dcfe78bd3e587def))


### Documentation

* add architecture, api, operations and development guides ([#203](https://github.com/syncyomi/syncyomi/issues/203)) ([2b0b55f](https://github.com/syncyomi/syncyomi/commit/2b0b55fd84d7a93ee14dff8b6fbcf80225fe679a))


### Tests

* add e2e frontend test ([#154](https://github.com/syncyomi/syncyomi/issues/154)) ([2ae1466](https://github.com/syncyomi/syncyomi/commit/2ae146628ba495242771132d8b554e5493b3509d))


### Dependencies

* bump @tanstack/vue-query in /web in the npm-minor-patch group ([#198](https://github.com/syncyomi/syncyomi/issues/198)) ([1e95a66](https://github.com/syncyomi/syncyomi/commit/1e95a66a644d94de26b1034dd845a379d642d8b2))

## [1.1.0](https://github.com/syncyomi/syncyomi/compare/v1.0.0...v1.1.0) (2026-07-10)


### Bug Fixes

* **db:** store sync timestamps in UTC ([#211](https://github.com/syncyomi/syncyomi/issues/211)) ([7cd9f18](https://github.com/syncyomi/syncyomi/commit/7cd9f181124b285d51188bf8925e55d2f004a3e6))
* **build:** lockfile mismatch ([#143](https://github.com/syncyomi/syncyomi/issues/143)) ([27dc7f8](https://github.com/syncyomi/syncyomi/commit/27dc7f8de06a05d6b1122fad9ae3a21e8248b7ee))
