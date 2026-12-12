# Memo: Target architecture for customer data

To: Architecture Board
From: Chief Architect

## Purpose
Customer data lives in every product system, copied between them overnight. Each new product adds another copy and another set of point-to-point feeds. We propose a target architecture in which customer data has one home and every system consumes it the same way, and we ask the board to approve the principles and the first transition.

## Principles
- One owner per data domain; the owner is a business role, not a system.
- Systems publish events; they do not query each other's databases.
- Consumers use published interfaces only.
- Buy what is standard, build what differentiates.
- Security and privacy are properties of the platform, not of each application.

## Today
Product systems each hold customer data. Nightly batch files move changes between them. The data warehouse receives a further copy. Channels read from whichever system they were first connected to. Nobody can say which copy is right.

## Target, in layers
- Channels: web, mobile app, branch, contact centre, partner portals.
- Experience services: onboarding, servicing, offers.
- Business services: customer, product, pricing, consent.
- Integration: event stream, interface gateway.
- Data: customer master, analytical store, archive.
- Platform: cloud runtime, monitoring, secrets.
Across all layers: identity and access; privacy and consent; observability.

## How a change of address flows in the target
Input: the customer changes their address in any channel. Process: the customer service validates it, records it once, and publishes an event. Output: product systems, the warehouse and correspondence pick up the event; the customer sees the new address everywhere.

## Build, buy or reuse
- Customer master: buy. Standard capability, mature products.
- Event stream: reuse the platform the payments team already runs.
- Consent service: build. Our consent model is specific and a source of trust.
- Interface gateway: buy.

## Who decides
The Architecture Board approves principles and exceptions. Domain owners decide the data model of their domain. Platform team decides runtime standards. Delivery teams decide everything inside their service.

## Transition
- Foundation: stand up the event stream and gateway; appoint domain owners.
- First domain: customer master live; channels read from it.
- Migration: product systems switch from batch files to events, one at a time.
- Retirement: nightly feeds and duplicate customer tables are switched off.
Running through all stages: data quality clean-up; interface catalogue.

## Risks
- Product teams keep private copies "just in case".
- Domain owners are named but not given time.
- The first migration takes so long that confidence is lost.

## What we ask the board
1. Approve the five principles.
2. Approve the layered target architecture.
3. Approve customer master as the first domain.
