# Podzone Documentation Index

This folder is the canonical engineering documentation for Podzone. Do not use
parallel draft folders as source of truth. Agents and humans should start here
and follow the links below.

## Canonical Flow

```text
00 Governance
  -> 00 Project vision
  -> 01 SRS
  -> 02 Architecture overall
  -> 03 Architecture detail design
  -> 04 Sprint slice
  -> 05 Agent task/process
  -> 06 Recovery evidence
  -> 08 ADR (when an architecture boundary decision is made)
  -> 09 PZEP (when a cross-component feature is proposed)
```

Coding starts only after the target work links back to this chain.

Read [STATUS_CURRENT.md](./STATUS_CURRENT.md) first — it is the living
snapshot of what works, what is missing and what comes next.

## Start Here

0. [Governance](./00-governance/README.md)
   Agent working rules, ready/done gates, traceability, naming, and review.
1. [Project Vision](./00-project-vision/README.md)
   Product vision, actors, business flows, domain map, and BA requirements.
2. [SRS](./01-srs/README.md)
   System requirements, MVP backbone, and traceability matrix.
3. [Architecture Overall](./02-architecture-overall/README.md)
   System context, containers, and who owns which data.
4. [Architecture Detail Design](./03-architecture-detail-design/README.md)
   Records, roles, actions, jobs, and deployment.
5. [Sprints](./04-sprints/README.md)
   Small delivery slices that agents can implement.
6. [Process](./05-process/README.md)
   SDLC rules, spec-first vertical slices, task templates, and review checklist.
7. [Recovery](./06-recovery/README.md)
   History of the first code base and its recovery.
8. [Problems](./07-problems/)
   Dated issue notes and recovery evidence.
9. [ADR](./08-adr/README.md)
   Architecture Decision Records — service boundaries, data ownership,
   cross-service communication, technology/pattern choices.
10. [PZEP](./09-pzep/README.md)
    Podzone Enhancement Proposals — feature-level design for
    cross-component changes.
11. [Knowledge Base](./10-knowledge-base/README.md)
    Concise runtime/infra incident notes from live debugging — search here
    before re-debugging a symptom that looks familiar.

## Main flow

```text
sign up or sign in at the address of a workspace
  -> make a store and a partner
  -> make a product, draw and approve its design
  -> place an order
  -> work on it until it is delivered
```

A change must not break it.

## History

ADRs, PZEPs, sprints, problems and the knowledge base describe the code of their time. Links in them to files that are gone
lead to the last commit that had them. The first services (`auth`, `iam`, `onboarding`, `backoffice`, `partner`, `design`,
`mockup`) were removed on 2026-12-24.

## Agent Rule

An agent task is not ready unless it names:

- governance rule: [Agent Working Rule](./00-governance/agent-working-rule.md);
- SRS requirement ID;
- requirement doc;
- architecture/C4 doc when relevant;
- API/DB contract when relevant;
- sprint slice or explicit task file;
- allowed files or module boundaries;
- acceptance criteria and verification command.
