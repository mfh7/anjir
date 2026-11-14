# SO code review (Terra) round 3

Round 2 minor 1: resolved — `anjirlib/cli/main.py:536` preserves exact known internal addresses and falls back to the supplied token on resolution failure; pinned by `tests/test_occupancy.py:475` `TestPartyAddresses.test_t15_party_grammar`.

Round 2 minor 2: resolved — `anjirlib/core/views.py:122,206,360,407,433` renders addresses relative to the caller/viewer project; pinned by `tests/test_occupancy.py:2060` `TestViewsApi.test_t31_views_api`.

Round 2 minor 3: resolved — `anjirlib/core/views.py:360` retains `sessions.name` as the status label and `anjirlib/cli/render.py:80` appends the seat display; pinned by `tests/test_occupancy.py:2060` `TestViewsApi.test_t31_views_api`.

Round 2 minor 4: resolved — conversation-project scoping is applied at `anjirlib/core/views.py:111`, `anjirlib/core/notices.py:86,165,230,293`, and `anjirlib/core/outbox.py:147`; pinned by `tests/test_occupancy.py:499` `TestPartyAddresses.test_t16_handle_normalization`.

OK
