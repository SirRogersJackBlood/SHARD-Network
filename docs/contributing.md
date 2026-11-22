# Contributing and security disclosure

SHARD is open source from day one. The design must not depend on any single team.

## Reporting a security issue

Please report security issues privately, not in a public issue.

- **What to report:** anything that could expose user data, forge a node identity, let a
  virtual or unapproved TPM enrol, break threshold assumptions, or make a claim on this site
  false.
- **How:** a private security advisory on the project repository once it is public. Until then,
  contact the maintainers directly. A dedicated security contact and PGP / post-quantum
  encryption key will be published here before Phase 3.
- **What to include:** the affected page or component, the attack, its preconditions, and a
  proof of concept if you have one.
- **What happens next:** acknowledgement within 5 working days, a fix or a documented limitation
  on {doc}`known-limits`, and public credit if you want it.

Design-level findings in this draft are welcome too, and are fixed by changing the spec.

## How review works

| Change | Review required |
|---|---|
| Typo, wording, broken link | One maintainer |
| A spec page's *Decided* section | Two maintainers and a written rationale |
| Anything on the security path ({doc}`crypto-register`) | Two maintainers plus external review before promotion |
| Closing a row on {doc}`open-decisions` | Public discussion period before merge |

Every pull request must pass the build and the acceptance checks:

```powershell
.\build.ps1 -Check
```

## Writing rules for this site

These rules are enforced by `tools/check_acceptance.py`.

1. Every claim about another project links to its source on the same line.
2. Every primitive on the security path names its standard (FIPS number, SP number or RFC) on
   {doc}`crypto-register`.
3. Project primitives are marked **not on the security path** wherever they are described.
4. Use **post-quantum** for classical algorithms that resist quantum attacks. Do not use
   quantum-sounding names for anything that does not involve quantum hardware.
5. No token price, return, or launch-date promises.
6. Diagrams are committed as SVG source under `docs/diagrams/`, not only as raster images.
7. Every spec page states what is decided, what is open, and what would change the decision.

## Building the site

```powershell
.\build.ps1
```

The build uses pinned dependencies (`requirements.txt`), treats warnings as errors and fixes
`SOURCE_DATE_EPOCH`, so two builds from the same commit produce identical output.
