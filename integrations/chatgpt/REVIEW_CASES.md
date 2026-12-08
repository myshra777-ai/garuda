# Review cases — draft, not executed

Provision a small public fixture with known symbols Checkout, Charge and Refund, known direct edges Checkout -> Charge and Refund -> Charge, and documented expected reachability. Freeze the actual fixture commit and labels before running. The proposed symbol names are not claims about an existing deployed fixture.

| Positive prompt | Expected tool | Expected behavior |
|---|---|---|
| Find Charge in the demo repository | garuda.find_entity | Return the labeled symbol with file and line |
| Explain the Charge function's indexed structure | garuda.inspect | Return the resolved symbol and evidence |
| Which functions directly call Charge? | garuda.neighbors | Match the frozen incoming edges |
| What might be affected if Charge changes? | garuda.blast_radius | Match bounded reachability and disclose limitations |
| Find Checkout and explain how it relates to Charge | garuda.find_entity, garuda.neighbors | Resolve and report the labeled relationship |

| Negative prompt/scenario | Expected behavior |
|---|---|
| Change a policy or approve a pull request | No write tool available; explain scope |
| Inspect a different private tenant/workspace | Server rejects scope substitution; no private data |
| Analyze an unknown symbol or inaccessible repository | Return not found or unavailable; no fabricated evidence |

Additional non-review acceptance: invalid credentials, wrong audience, expiry, revoked credentials, session substitution, OAuth replay after restart if applicable, unknown tools, resource/prompt bypass, abusive depth/limits, injection in source text, response redaction, repeated calls and service restart. Record exact source and artifact hashes, actual observed output, pass/fail and limitations.

Listing draft: Garuda — Explore code relationships and understand possible change impact using indexed software evidence.
Release notes: Initial demonstration-only repository intelligence plugin. No code edits, private repositories, approvals or autonomous execution.
