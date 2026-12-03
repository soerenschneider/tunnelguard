# Changelog

## [1.2.0](https://github.com/soerenschneider/tunnelguard/compare/v1.1.1...v1.2.0) (2026-12-03)


### Features

* back off repeated peer resets ([56f2d9c](https://github.com/soerenschneider/tunnelguard/commit/56f2d9c23f596c9d786ccba1f312933acf349377))
* cancel commands on shutdown ([2b30966](https://github.com/soerenschneider/tunnelguard/commit/2b30966e666b05b42e060bbbfeae0c665ea60000))
* cap peer reset backoff at 8m ([64f4f2d](https://github.com/soerenschneider/tunnelguard/commit/64f4f2d726e2b29287ba6509b9c9f164a679a769))
* **metrics:** add go runtime metrics ([cdbe84d](https://github.com/soerenschneider/tunnelguard/commit/cdbe84df02d5539f7603c512541c9ccb14b51c02))


### Bug Fixes

* allow resetting FQDN endpoints ([6a28492](https://github.com/soerenschneider/tunnelguard/commit/6a284925ddd99c1d0beae57d35a7c3357ecc639c))
* check for wg binaries at startup ([39ae9d0](https://github.com/soerenschneider/tunnelguard/commit/39ae9d09dcd993d5d42b067782f54c72c60d424e))
* **config:** validate config ([6ae665c](https://github.com/soerenschneider/tunnelguard/commit/6ae665ce229e8213be7376b217970f6821749332))
* **deps:** bump go to 1.27.4 ([cc48d57](https://github.com/soerenschneider/tunnelguard/commit/cc48d57fc9c030df65c48628ee5a63daac532c3d))
* handle SIGTERM ([967aa9e](https://github.com/soerenschneider/tunnelguard/commit/967aa9eb822e38340c8ff449756b1dc2abcced67))
* **metrics:** avoid int overflow conversion ([3122a82](https://github.com/soerenschneider/tunnelguard/commit/3122a82a7466084bcbb7e8039959b0d649b7de6f))
* **metrics:** disable writer if default path is missing ([b20e7c9](https://github.com/soerenschneider/tunnelguard/commit/b20e7c9bbb6bd8caa4a6885e2415382e9e9ec199))
* **metrics:** don't exit on write failure ([1c8c105](https://github.com/soerenschneider/tunnelguard/commit/1c8c10587fd5a6f3a58b066548098a36b741261c))
* **metrics:** drop series of removed peers ([42b9825](https://github.com/soerenschneider/tunnelguard/commit/42b98257d8496f8b87e4d87d3208c02181cb5d10))
* **metrics:** escape label values ([d6ee1f9](https://github.com/soerenschneider/tunnelguard/commit/d6ee1f9741539fc5fdf25b629ba364d691513b2a))
* **metrics:** fix typo in handshake timestamp metric name ([9eeffeb](https://github.com/soerenschneider/tunnelguard/commit/9eeffebfac36a8bb1ef779115f160ecf90413592))
* **metrics:** log write failures only once ([153243a](https://github.com/soerenschneider/tunnelguard/commit/153243a74988a6a72665a6570c5f9a66dc5a2e30))
* **metrics:** match HELP and TYPE to resets metric name ([e20b1bd](https://github.com/soerenschneider/tunnelguard/commit/e20b1bdfd17b1cfe329d6f9e8d3b1f45a8b6f098))
* **metrics:** write file atomically and at startup ([e0486e2](https://github.com/soerenschneider/tunnelguard/commit/e0486e25071011318a7a6cdfb19aaacdae2f56ab))
* **wg:** add command timeouts ([3f11698](https://github.com/soerenschneider/tunnelguard/commit/3f1169855458c8c7913ff76f96af34a9ad600333))
* **wg:** handle comments and case in config ([87471f2](https://github.com/soerenschneider/tunnelguard/commit/87471f2e8c54874ae77ef35cc0709fb3dcd60866))
* **wg:** match interface name exactly ([3dcde01](https://github.com/soerenschneider/tunnelguard/commit/3dcde0101020db92c67de769cd47fddb0649c771))
* **wg:** return error instead of exiting ([69ebe90](https://github.com/soerenschneider/tunnelguard/commit/69ebe908540ccef5450b551d9b62990e7655e17b))
* **wg:** skip unparsable lines in wg output ([9cde924](https://github.com/soerenschneider/tunnelguard/commit/9cde924f0fdb1653e59f7595085d14959ca5f20b))

## [1.2.0](https://github.com/soerenschneider/tunnelguard/compare/v1.1.1...v1.2.0) (2026-12-03)


### Features

* back off repeated peer resets ([56f2d9c](https://github.com/soerenschneider/tunnelguard/commit/56f2d9c23f596c9d786ccba1f312933acf349377))
* cancel commands on shutdown ([2b30966](https://github.com/soerenschneider/tunnelguard/commit/2b30966e666b05b42e060bbbfeae0c665ea60000))
* cap peer reset backoff at 8m ([64f4f2d](https://github.com/soerenschneider/tunnelguard/commit/64f4f2d726e2b29287ba6509b9c9f164a679a769))
* **metrics:** add go runtime metrics ([cdbe84d](https://github.com/soerenschneider/tunnelguard/commit/cdbe84df02d5539f7603c512541c9ccb14b51c02))


### Bug Fixes

* allow resetting FQDN endpoints ([6a28492](https://github.com/soerenschneider/tunnelguard/commit/6a284925ddd99c1d0beae57d35a7c3357ecc639c))
* check for wg binaries at startup ([39ae9d0](https://github.com/soerenschneider/tunnelguard/commit/39ae9d09dcd993d5d42b067782f54c72c60d424e))
* **config:** validate config ([6ae665c](https://github.com/soerenschneider/tunnelguard/commit/6ae665ce229e8213be7376b217970f6821749332))
* **deps:** bump go to 1.27.4 ([cc48d57](https://github.com/soerenschneider/tunnelguard/commit/cc48d57fc9c030df65c48628ee5a63daac532c3d))
* handle SIGTERM ([967aa9e](https://github.com/soerenschneider/tunnelguard/commit/967aa9eb822e38340c8ff449756b1dc2abcced67))
* **metrics:** avoid int overflow conversion ([3122a82](https://github.com/soerenschneider/tunnelguard/commit/3122a82a7466084bcbb7e8039959b0d649b7de6f))
* **metrics:** disable writer if default path is missing ([b20e7c9](https://github.com/soerenschneider/tunnelguard/commit/b20e7c9bbb6bd8caa4a6885e2415382e9e9ec199))
* **metrics:** don't exit on write failure ([1c8c105](https://github.com/soerenschneider/tunnelguard/commit/1c8c10587fd5a6f3a58b066548098a36b741261c))
* **metrics:** drop series of removed peers ([42b9825](https://github.com/soerenschneider/tunnelguard/commit/42b98257d8496f8b87e4d87d3208c02181cb5d10))
* **metrics:** escape label values ([d6ee1f9](https://github.com/soerenschneider/tunnelguard/commit/d6ee1f9741539fc5fdf25b629ba364d691513b2a))
* **metrics:** fix typo in handshake timestamp metric name ([9eeffeb](https://github.com/soerenschneider/tunnelguard/commit/9eeffebfac36a8bb1ef779115f160ecf90413592))
* **metrics:** log write failures only once ([153243a](https://github.com/soerenschneider/tunnelguard/commit/153243a74988a6a72665a6570c5f9a66dc5a2e30))
* **metrics:** match HELP and TYPE to resets metric name ([e20b1bd](https://github.com/soerenschneider/tunnelguard/commit/e20b1bdfd17b1cfe329d6f9e8d3b1f45a8b6f098))
* **metrics:** write file atomically and at startup ([e0486e2](https://github.com/soerenschneider/tunnelguard/commit/e0486e25071011318a7a6cdfb19aaacdae2f56ab))
* **wg:** add command timeouts ([3f11698](https://github.com/soerenschneider/tunnelguard/commit/3f1169855458c8c7913ff76f96af34a9ad600333))
* **wg:** handle comments and case in config ([87471f2](https://github.com/soerenschneider/tunnelguard/commit/87471f2e8c54874ae77ef35cc0709fb3dcd60866))
* **wg:** match interface name exactly ([3dcde01](https://github.com/soerenschneider/tunnelguard/commit/3dcde0101020db92c67de769cd47fddb0649c771))
* **wg:** return error instead of exiting ([69ebe90](https://github.com/soerenschneider/tunnelguard/commit/69ebe908540ccef5450b551d9b62990e7655e17b))
* **wg:** skip unparsable lines in wg output ([9cde924](https://github.com/soerenschneider/tunnelguard/commit/9cde924f0fdb1653e59f7595085d14959ca5f20b))

## [1.1.1](https://github.com/soerenschneider/tunnelguard/compare/v1.1.0...v1.1.1) (2026-09-04)


### Bug Fixes

* do not ignore peers that have a last handshake value of 0 ([8b98ad2](https://github.com/soerenschneider/tunnelguard/commit/8b98ad29d5a92dedbfade25a3e7044cf264bd3a4))

## [1.1.0](https://github.com/soerenschneider/tunnelguard/compare/v1.0.1...v1.1.0) (2025-04-18)


### Features

* add metric that holds version info ([138d57d](https://github.com/soerenschneider/tunnelguard/commit/138d57d54d7cdc59d0a337a7971c571c25f55e91))

## [1.0.1](https://github.com/soerenschneider/tunnelguard/compare/v1.0.0...v1.0.1) (2025-03-23)


### Bug Fixes

* **deps:** bump alpine from 3.20.2 to 3.20.3 ([d0c5a03](https://github.com/soerenschneider/tunnelguard/commit/d0c5a0315ead647e1ffc9f6d2310ca9e3f1719d9))
* **deps:** bump alpine from 3.20.3 to 3.21.3 ([8ce48d4](https://github.com/soerenschneider/tunnelguard/commit/8ce48d4550eb9a752067b152a2df4fa9a84a2e0d))
* **deps:** bump alpine from 3.20.3 to 3.21.3 ([e047cde](https://github.com/soerenschneider/tunnelguard/commit/e047cded32b27c1def725dd2911217f4ad670a18))
* **deps:** bump golang from 1.23.1 to 1.23.3 ([63c6eae](https://github.com/soerenschneider/tunnelguard/commit/63c6eaeca64eb31254aa19d82bab834a17b8afdf))
* **deps:** bump golang from 1.23.3 to 1.24.0 ([46a2b26](https://github.com/soerenschneider/tunnelguard/commit/46a2b262e9d1b8b47f70ceb23ab14d6fc0fdad38))
* **deps:** bump golang from 1.23.3 to 1.24.0 ([c137ba2](https://github.com/soerenschneider/tunnelguard/commit/c137ba2deac0a22128285d26f750eb77ac136738))

## 1.0.0 (2024-11-23)


### Features

* support ipv6 ([60f24a1](https://github.com/soerenschneider/tunnelguard/commit/60f24a11c5f9ecc233cc659456c12fe400e26351))
