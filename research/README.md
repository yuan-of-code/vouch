# The attribution gap

**Research note 01 · December 2026**

We sampled **1,875 recent commits** across **20 popular repositories**. Only **8.9%** carry explicit agent attribution. **26%** come from automation bots, and **65%** carry no authorship signal at all.

- Agent-native projects (7 repos): **17.9%** of 700 commits attributed
- Mainstream projects (13 repos): **3.5%** of 1,175 commits attributed

## Attribution by repository

Share of the most recent commits since 2026-01-01. Repositories with fewer than 50 recent commits are omitted.

| Repository | n | agent | bot |
|---|---:|---:|---:|
| modelcontextprotocol/servers | 100 | 51.0% | 2% |
| github/spec-kit | 100 | 44.0% | 1% |
| pmndrs/zustand | 100 | 15.0% | 2% |
| anthropics/anthropic-sdk-python | 100 | 13.0% | 80% |
| obra/superpowers | 100 | 9.0% | 0% |
| colinhacks/zod | 100 | 7.0% | 0% |
| sharkdp/bat | 100 | 5.0% | 0% |
| vercel/ai | 100 | 5.0% | 38% |
| Textualize/rich | 100 | 5.0% | 0% |
| expressjs/express | 81 | 4.9% | 40% |
| honojs/hono | 100 | 3.0% | 31% |
| microsoft/playwright-mcp | 100 | 3.0% | 31% |
| shadcn-ui/ui | 100 | 1.0% | 70% |
| fastapi/fastapi | 100 | 0.0% | 79% |
| junegunn/fzf | 100 | 0.0% | 8% |
| tiangolo/typer | 100 | 0.0% | 70% |
| openai/openai-python | 100 | 0.0% | 42% |
| sindresorhus/ky | 100 | 0.0% | 0% |
| pallets/flask | 90 | 0.0% | 0% |

## What disclosure reveals

Line-level ownership from two full scans with `vouch` 0.1:

| Repository | Commits | Agent commits | Tracked lines | Agent-owned lines |
|---|---:|---:|---:|---:|
| obra/superpowers | 661 | 88 (13.3%) | 36,914 | **12,732 (34.5%)** |
| unjs/ofetch | 414 | 1 (0.2%) | 7,091 | **34 (0.5%)** |

In `superpowers`, agent commits are **2.6×** larger than the average commit (13% of commits produced 35% of the lines).

## Findings

1. **Attribution is bimodal.** Agent-native projects disclose **5.1×** more agent authorship than mainstream projects.
2. **Automation already outnumbers agents 2.9 : 1** — 487 bot commits vs 166 agent commits.
3. **65% of commits carry no authorship signal.** Absence of attribution is not absence of agents; it is absence of evidence.
4. **When disclosed, agent commits are large** — 13% of commits produced 35% of the lines in the most agent-native repo scanned.

## Method & limits

- 20 public repositories; the 100 most recent commits per repo since 2026-01-01 via the GitHub REST API, fetched 2026-12-02; 1,875 commits total.
- **Agent attribution** requires an explicit signal: agent identity in the author login/email, a `Co-authored-by` trailer, `Generated with/by`, or 🤖.
- **Automation** is counted separately: GitHub `Bot` accounts, renovate, dependabot, github-actions and release bots. They are not coding agents.
- **Line ownership** was measured with `vouch scan`: `git blame` over the tracked tree joined with the same provenance rules.
- **Limits.** This measures *disclosure*, not total AI usage. Inline completions and editors that do not write trailers are invisible here. The window is recent, not full history. Login matching can miss unusual bot accounts.

Raw data: [attribution-scan.csv](attribution-scan.csv) · Designed version: [2026-12-attribution-gap.html](2026-12-attribution-gap.html)
