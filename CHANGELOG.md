# Changelog

## [1.8.1](https://github.com/prompts-on-the-job/potj-mcp/compare/v1.8.0...v1.8.1) (2026-12-28)


### Bug Fixes

* ask agents for a title only if the user gave or approved it ([#48](https://github.com/prompts-on-the-job/potj-mcp/issues/48)) ([9166632](https://github.com/prompts-on-the-job/potj-mcp/commit/9166632217d5dd2364697beb6aaca06a05ef8d63))

## [1.8.0](https://github.com/prompts-on-the-job/potj-mcp/compare/v1.7.0...v1.8.0) (2026-12-23)


### Features

* attach an SBOM to releases ([#47](https://github.com/prompts-on-the-job/potj-mcp/issues/47)) ([64f35d3](https://github.com/prompts-on-the-job/potj-mcp/commit/64f35d338f3728d95f2891384aa7cb7d17f51622))


### Bug Fixes

* include output schemas in the tool list ([#45](https://github.com/prompts-on-the-job/potj-mcp/issues/45)) ([2ce6e99](https://github.com/prompts-on-the-job/potj-mcp/commit/2ce6e99f5f9056508d494f1e23af203d2723f1f4))

## [1.7.0](https://github.com/prompts-on-the-job/potj-mcp/compare/v1.6.0...v1.7.0) (2026-12-21)


### Features

* add prompt_create, which saves a draft prompt on the website ([#42](https://github.com/prompts-on-the-job/potj-mcp/issues/42)) ([361c801](https://github.com/prompts-on-the-job/potj-mcp/commit/361c8015675ff467725c3696370e101ef7400a7d))

## [1.6.0](https://github.com/prompts-on-the-job/potj-mcp/compare/v1.5.0...v1.6.0) (2026-12-17)


### Features

* count prompt_get calls per prompt in Redis ([#39](https://github.com/prompts-on-the-job/potj-mcp/issues/39)) ([f561a19](https://github.com/prompts-on-the-job/potj-mcp/commit/f561a192d9e396df1a9be1095f09f89f5c2b5136))
* log the client and tool of every request ([#36](https://github.com/prompts-on-the-job/potj-mcp/issues/36)) ([cfc9a8d](https://github.com/prompts-on-the-job/potj-mcp/commit/cfc9a8dba9993a10706c8d021d93d3bbc2ce735e))

## [1.5.0](https://github.com/prompts-on-the-job/potj-mcp/compare/v1.4.0...v1.5.0) (2026-12-10)


### Features

* link to the prompt's page in the prompt_get output ([#34](https://github.com/prompts-on-the-job/potj-mcp/issues/34)) ([75443ca](https://github.com/prompts-on-the-job/potj-mcp/commit/75443cae08db462b32d7765cbda39d92cb399bb1))

## [1.4.0](https://github.com/prompts-on-the-job/potj-mcp/compare/v1.3.0...v1.4.0) (2026-12-09)


### Features

* annotate the tools as read-only ([#31](https://github.com/prompts-on-the-job/potj-mcp/issues/31)) ([090ad39](https://github.com/prompts-on-the-job/potj-mcp/commit/090ad397be8d5c941e4a7512c525524058d9920d))

## [1.3.0](https://github.com/prompts-on-the-job/potj-mcp/compare/v1.2.0...v1.3.0) (2026-12-09)


### Features

* log JSON without a terminal, coloured text with one ([#29](https://github.com/prompts-on-the-job/potj-mcp/issues/29)) ([8244fb1](https://github.com/prompts-on-the-job/potj-mcp/commit/8244fb107f573f64630e3f49d2430af72ac4c64a))

## [1.2.0](https://github.com/prompts-on-the-job/potj-mcp/compare/v1.1.0...v1.2.0) (2026-12-08)


### Features

* **tool:** prepare for categories, tags and prompt types ([#20](https://github.com/prompts-on-the-job/potj-mcp/issues/20)) ([85dd48f](https://github.com/prompts-on-the-job/potj-mcp/commit/85dd48f8ae3e752f47ed2544f942becf05e9d99f))
* **tool:** support categories and tags ([#26](https://github.com/prompts-on-the-job/potj-mcp/issues/26)) ([5b7cbe3](https://github.com/prompts-on-the-job/potj-mcp/commit/5b7cbe360eb90ced52c921538acc05470006c765))

## [1.1.0](https://github.com/prompts-on-the-job/potj-mcp/compare/v1.0.0...v1.1.0) (2026-12-08)


### Features

* support MCP protocol version 2026-07-28 ([#18](https://github.com/prompts-on-the-job/potj-mcp/issues/18)) ([b566452](https://github.com/prompts-on-the-job/potj-mcp/commit/b566452a9229221f730300900a2b34319c082b20))
* **tool:** search prompts by words and meaning ([#14](https://github.com/prompts-on-the-job/potj-mcp/issues/14)) ([e2e2fe9](https://github.com/prompts-on-the-job/potj-mcp/commit/e2e2fe9e304fa2a7e0d4bd01f3218c936b1bbab4))


### Bug Fixes

* resolve Dependabot and code scanning alerts ([#15](https://github.com/prompts-on-the-job/potj-mcp/issues/15)) ([5e7168b](https://github.com/prompts-on-the-job/potj-mcp/commit/5e7168b80b9b4cb4cbd1234b62cc87ff88f9f3e4))

## 1.0.0 (2026-12-03)


### Features

* **auth:** take the organization from the organization claim ([#4](https://github.com/prompts-on-the-job/potj-mcp/issues/4)) ([62008cb](https://github.com/prompts-on-the-job/potj-mcp/commit/62008cb1b49f5f83d4bb10d756470c4bc6afc679))
* container image, health probes and graceful shutdown ([#6](https://github.com/prompts-on-the-job/potj-mcp/issues/6)) ([3f283e2](https://github.com/prompts-on-the-job/potj-mcp/commit/3f283e2550f8fe78d7d16fae26d4e3b10080ac89))
* **tool:** First start of prompt search tools ([#1](https://github.com/prompts-on-the-job/potj-mcp/issues/1)) ([dd43de7](https://github.com/prompts-on-the-job/potj-mcp/commit/dd43de7cebc87eb163e6f09856dc5fb8ac693c40))
* **tool:** search and get prompts per organization ([#5](https://github.com/prompts-on-the-job/potj-mcp/issues/5)) ([4f17df1](https://github.com/prompts-on-the-job/potj-mcp/commit/4f17df14e0ee8df686d2bc126bf1ebb11f877847))
