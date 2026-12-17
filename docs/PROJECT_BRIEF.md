# Project Brief — Nexus

## 1. Problem Statement
Shared physical and operational resources (meeting rooms, lab instruments, vehicles, studio gear, sports courts, appointment slots) suffer from double-booking race conditions when multiple users request overlapping time windows simultaneously. Naive check-then-insert application logic fails under concurrent load.

## 2. Solution Summary
**Nexus** is a universal, industry-agnostic resource booking and scheduling platform built to demonstrate deterministic concurrency control in a Go + MySQL backend. Every reservation write runs inside a MySQL InnoDB transaction that locks the target resource row (`SELECT ... FOR UPDATE`), validates availability windows and half-open interval overlap (`existing.start < requested.end AND existing.end > requested.start`), supports idempotent retries, and preserves a complete booking audit trail.

## 3. Target Use Cases
- Corporate meeting rooms and hot-desking spaces
- University laboratory equipment & compute nodes
- Sports facilities and courts
- Equipment & camera/AV rentals
- Fleet/vehicle reservations and appointment slots

## 4. Roles
| Role | Capabilities |
|---|---|
| **Admin** | Create/edit/activate/deactivate resources, configure availability windows & categories, view all bookings/audit history, cancel any booking. |
| **Member** | Search active resources, inspect availability slots, create reservations (with idempotency support), view & cancel own reservations, inspect own booking history. |

## 5. Core Engineering Objective
Prove via automated multi-goroutine integration tests against real MySQL that simultaneous overlapping booking requests for the same resource yield **exact 1 winner and N-1 `409 Conflict` rejections**, while adjacent non-overlapping slots (`10:00–11:00` and `11:00–12:00`) both succeed.
