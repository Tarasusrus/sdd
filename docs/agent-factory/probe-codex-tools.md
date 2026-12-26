# Проба: какие инструменты видит модель у Codex 0.180.0 (2026-12-26)

Подставной сервер Responses API на компьютере, без входа в подписку; отдельная `CODEX_HOME`; `codex exec --json --skip-git-repo-check --ephemeral --dangerously-bypass-approvals-and-sandbox -`; модель `gpt-6.2-sol`; сервер MCP `bench` с одним инструментом `run`. Инструменты взяты из самого запроса: у этой модели они лежат не в поле `tools`, а в элементе `input` вида `additional_tools`.

| Настройка | Что видит модель |
|---|---|
| Как в D11 (`shell_tool`, `apps`, `multi_agent`, `remote_plugin`, `view_image` выключены, `web_search = "disabled"`) | `exec`, `wait`, `request_user_input_async`, `send_message_to_user_async`, `list_agent_models`, `clock.sleep`, шесть инструментов помощников (`spawn_agent` и другие). `run` отдельно не виден |
| То же и свой каталог моделей без `apply_patch_tool_type`, `tool_mode`, `experimental_supported_tools` | `exec` пропал. Помощники остались, `run` спрятан за `tool_search` |
| То же, `[agents] enabled = false`, в каталоге ещё `supports_search_tool = false` и без `multi_agent_version` | `run`, три инструмента чтения ресурсов MCP, `request_user_input`. Больше ничего |

Последняя настройка — `probe-codex-config.toml` рядом (в нём пути образа и подставной сервер пробы), каталог получен правкой вывода `codex debug models --bundled` (`model_catalog_json`). `features.multi_agent` устарел: помощников он не выключает, программа об этом предупреждает.
В запрос всё равно попадает список встроенных навыков (около 4 КБ текста).
Не проверено: настоящий вход и его коннекторы, реальный вызов `run` моделью, контейнер.
