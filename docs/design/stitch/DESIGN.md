# DAFTECH Event Ticketing Management System — Shared Design System (`DESIGN.md`)

**Document Status:** Proposed Design System Baseline (Pending Stakeholder & Team Approval)  
**Authoritative Functional & Technical Baseline:** [phase-1-requirements-and-architecture-final.md](file:///home/blart/Documents/Daftech/docs/phase1/phase-1-requirements-and-architecture-final.md) *(Phase 1 v4.0 — Frozen)*  
**Target Deliverable Scope:** Shared visual language, tokens, component rules, domain UI patterns, portal navigation architecture, and screen inventory across all 4 DAFTECH portals prior to Stitch screen generation.

> **Authority & Assumption Legend**
> - **`[Phase 1 v4.0]`** — Derived directly from the frozen Phase 1 v4.0 specification, decisions register (`DEC-01`–`DEC-33`), or original SRS.
> - **`[Frontend Audit]`** — Directly observed in the existing Phase 2 Angular workspace (`frontend/`).
> - **`[Proposed Visual Assumption]`** — Visual, typographic, color, layout, or UX design choice proposed for consistency where Phase 1 v4.0 is silent.
> - **`[Open-Question]` / `[External-Dep]`** — Carried over from Phase 1 v4.0 (`UR-01`, `UR-02`, `UR-05`, `UR-07`, `UR-09`) or unspecified Angular sub-routes requiring implementation confirmation.

---

## 1. Documentation Authority & Existing Frontend Audit

### 1.1 Phase 1 Authority & Resolved Conflicts

Phase 1 v4.0 ([phase-1-requirements-and-architecture-final.md](file:///home/blart/Documents/Daftech/docs/phase1/phase-1-requirements-and-architecture-final.md)) is the **single authoritative specification**. Older or superseded documents—specifically the initial-draft review ([phase-1-review-report.md](file:///home/blart/Documents/Daftech/docs/phase1/phase-1-review-report.md)) and the original SRS's ASP.NET Core 9 / C# / Entity Framework Core stack entries—do not override v4.0:

1. **Backend Stack (`DEC-01`):** Golang (Gin + GORM + PostgreSQL) replaces ASP.NET Core 9 / C# while retaining Angular and PostgreSQL.
2. **Single `events.status` Lifecycle (`DEC-03`):** Superseded initial drafts split event status into `review_status` and `publication_status`. Phase 1 v4.0 mandates a single `events.status` enum (`DRAFT`, `PENDING_REVIEW`, `CHANGES_REQUESTED`, `APPROVED`, `REJECTED`, `SUSPENDED`) where `APPROVED` immediately publishes the event for public browsing and sales.
3. **Entrance QR Verification In Scope (`DEC-15`):** Although the superseded initial draft excluded real-time entrance scanning, Phase 1 v4.0 includes `POST /api/v1/organizer/events/:id/tickets/verify` and an Organizer portal verification view (`/organizer/verify-tickets`) to satisfy SRS §4.4 and §5 (Event Performance attendance reporting).
4. **SkyPay Initiation & Verification (`DEC-30`):** Payment verification uses state-mutating `POST /api/v1/payments/:id/verify` (with read-only `GET /api/v1/payments/:id`), and initiation tracks `INITIATING` and `INITIATION_UNKNOWN` states alongside `PENDING`, `SUCCESS`, `FAILED`, and `CANCELLED`.
5. **Suspended Events & Refund Resolution (`DEC-28`, `DEC-33`):** Late `SUCCESS` payments arriving on `SUSPENDED` events or expired sold-out holds transition orders to `REFUND_REQUIRED` (no tickets or commissions issued), closed administratively via `POST /api/v1/admin/orders/:id/resolve-refund` -> `REFUNDED` (`tickets.status = 'CANCELLED'`).
6. **Ticket Category Soft Deactivation (`DEC-31`):** Physical deletion is permitted only with zero historical `reservation_items` / `order_items`; otherwise categories are soft-deactivated (`is_active = FALSE`).

### 1.2 Existing Angular Frontend Audit (`frontend/`) `[Frontend Audit]`

Inspection of `/home/blart/Documents/Daftech/frontend/` establishes the exact Phase 2 baseline:

| Aspect | Observed State in `frontend/` | Design System Implication |
|---|---|---|
| **Angular Version** | `^22.3.0` (`@angular/core`, `@angular/common`, `@angular/forms`, `@angular/router`, `@angular/platform-browser`, `@angular/build`, `@angular/cli`, `@angular/compiler-cli`); TypeScript `~6.0.2`; Vitest `^5.0.0`. | Use standalone components, `inject()`, Signals (`input()`, `output()`, `signal()`, `computed()`), and Angular built-in control flow (`@if`, `@for`, `@switch`). |
| **Styling Approach** | **Tailwind CSS v4** (`tailwindcss` `^4.3.5`, `@tailwindcss/postcss` `^4.3.5` in `devDependencies`), configured in `.postcssrc.json` and imported in `src/styles.css` via `@import "tailwindcss";`. | Custom design tokens should be expressed using Tailwind v4 CSS-first `@theme` variables in `src/styles.css` (no legacy `tailwind.config.js` exists). |
| **Installed UI Libraries** | **None.** No Angular Material, PrimeNG, Spartan, DaisyUI, icon library, Chart.js, or QR library is installed in `package.json`. | Stitch screens and future Angular components must rely on clean Tailwind CSS v4 primitives + custom/SVG icons rather than assuming Material/PrimeNG components. |
| **Existing Global Styles** | `src/styles.css` contains only `@import "tailwindcss";`. `app.css` and all component `.css` files are empty. `src/index.html` sets `<title>DAFTECH Event Ticketing</title>` with no external font links. | Typography tokens and `@theme` color variables will be introduced during Phase 3+/Phase 10 styling implementation. |
| **Existing Color & Typography Usage** | Existing Phase 2 shared components (`loading-state`, `error-state`, `empty-state`) use Tailwind defaults: `gray-50/200/300/500/600/900`, `blue-600`, `red-50/100/200/500/600/700`, `font-mono`, `rounded-xl`, `rounded-lg`, `rounded-full`. | Design tokens align with `slate-*` neutral surfaces, cobalt/navy brand accents, red error containers, and `font-mono` for `requestId` and reference IDs. Phase 2 shared components (`gray-*`) will be aligned to `slate-*` in Phase 10. |
| **Design-Related Dependencies** | `tailwindcss`, `@tailwindcss/postcss`, `postcss`. Phase 1 v4.0 (§10, §11) plans `Chart.js` for dashboards and `qrcode` for client-side QR rendering, neither of which is installed yet. | Do not assume `chart.js` or `qrcode` exist in `node_modules` today; design Chart.js visualizations and QR canvases cleanly for later installation. |
| **Existing Routing Scaffold** | `src/app/app.routes.ts` defines lazy feature groups: `'' -> redirectTo 'events'`, `'auth'`, `'events'`, `'customer'`, `'organizer'`, `'admin'`, `'**' -> redirectTo 'events'`. Each feature `*.routes.ts` currently has one placeholder child (`path: ''`). | Portal map preserves these 5 lazy feature roots (`auth`, `events`, `customer`, `organizer`, `admin`) and documents exact Phase 1 §10 child routes vs. pending sub-routes. |

---

## 2. Section A — Design Direction

### A.1 Visual Identity & Design Philosophy `[Proposed Visual Assumption]`
- **Identity Rooted in DAFTech Social:** Inspired by the official DAFTech SRS visual palette (deep navy `#0F2A4A`, authoritative cobalt `#1B5583`, and crisp cyan-teal `#0D9488` / `#0891B2` accents on clean white surfaces), the platform communicates **institutional financial trustworthiness** (for SkyPay checkout, commissions, and audit logs) paired with **approachable event vibrancy** (for public event discovery).
- **Philosophy — "Operational Clarity Meets Effortless Discovery":**
  - **Zero Visual Clutter:** High signal-to-noise ratio across data tables, checkout flows, and verification screens.
  - **Honest State Transparency:** Every lifecycle state (organizer approval, event review, reservation countdown, payment verification, ticket validity, manual refund resolution) is surfaced unambiguously without hiding rules or inventing automated actions that do not exist.
  - **Single Product, Role-Tailored Shells:** All 4 portals share identical color tokens, typography, card radii, form controls, and status pills while adapting navigation density to the user's task context.

### A.2 Portal Experience Modes
1. **Administrative & Organizer Workspaces (`ADMIN`, `ORGANIZER`):** **Desktop-first** (`1280px–1440px+`), persistent left sidebar, dense scannable tables with `tabular-nums`, split review panels (metadata + private document preview/download), date-filtered KPIs, and batch/export controls, gracefully collapsing to slide-over drawers on tablets/mobile.
2. **Public & Customer Experience (`PUBLIC`, `CUSTOMER`):** **Responsive mobile-to-desktop** (`375px` mobile through `1280px` desktop), clean top navigation, image-led event discovery grid, sticky checkout/reservation summary panel, and high-contrast scannable QR ticket views.
3. **Entrance Ticket Verification (`ORGANIZER`, `ADMIN`):** **Mobile and tablet-friendly** (`375px–1024px`) at `/organizer/verify-tickets`, designed for gate staff holding a phone or tablet: `>= 44px` tap targets, instant camera/manual toggle, and full-width high-contrast pass/fail result banners readable under variable venue lighting.

---

## 3. Section B — Color System `[Proposed Visual Assumption]`

All tokens below are designed for Tailwind CSS v4 (`@theme` in `src/styles.css`) and comply with WCAG 2.1 AA contrast (`>= 4.5:1` normal text, `>= 3:1` large text and UI boundaries).

### B.1 Core Brand & Accent Palette

| Token | Hex | Tailwind Nearest / Role | Usage |
|---|---|---|---|
| `--color-brand-primary` | `#0F2A4A` | Deep DAFTech Navy | Primary brand header accents, sidebar brand mark, primary headings emphasis, dark ticket header strip |
| `--color-brand-primary-hover` | `#163A66` | Navy Hover | Hover state on navy interactive surfaces |
| `--color-brand-action` | `#1D4ED8` | Cobalt Action Blue | Primary CTA buttons (`Reserve`, `Submit`, `Approve`, `Pay with SkyPay`), active nav indicator, focus rings (`#2563EB`) |
| `--color-brand-action-hover` | `#1E40AF` | Cobalt Hover | Hover state for primary action buttons and links |
| `--color-brand-accent` | `#0D9488` | Teal Accent | Category highlights, available inventory bars, verified check-in accent, chart series 2 |
| `--color-brand-tint` | `#EFF6FF` | Soft Cobalt Tint | Active sidebar item background, selected ticket category highlight, info tint |

### B.2 Background, Surface, Text & Border Hierarchy

| Category | Token | Hex | Usage |
|---|---|---|---|
| **Background** | `--color-bg-canvas` | `#F8FAFC` | Application page background (`slate-50`) across Customer, Organizer, and Admin shells |
| **Background** | `--color-bg-auth` | `#F1F5F9` | Authentication backdrop behind centered auth card (`slate-100`) |
| **Surface** | `--color-surface-card` | `#FFFFFF` | Cards, modals, tables, dropdowns, ticket cards, form panels |
| **Surface** | `--color-surface-subtle` | `#F1F5F9` | Table header rows, read-only summary boxes, empty state surface |
| **Surface** | `--color-surface-sidebar` | `#FFFFFF` | Locked light sidebar shell for Organizer and Admin portals with `1px solid #E2E8F0` right border, `#0F2A4A` brand header strip, and subtle `Admin` role chip on the Admin Portal |
| **Text** | `--color-text-primary` | `#0F172A` | Headings, primary data values, table body (`15.4:1` on `#FFFFFF`) |
| **Text** | `--color-text-secondary` | `#475569` | Descriptions, metadata, secondary table columns (`6.4:1` on `#FFFFFF`) |
| **Text** | `--color-text-muted` | `#64748B` | Captions, placeholders, timestamps, helper hints (`4.7:1` on `#FFFFFF`) |
| **Text** | `--color-text-inverse` | `#FFFFFF` | Text on `#0F2A4A` / `#1D4ED8` / `#DC2626` solid surfaces |
| **Border** | `--color-border-subtle` | `#E2E8F0` | Card outlines, table row dividers, input default borders |
| **Border** | `--color-border-strong` | `#CBD5E1` | Interactive control borders, hover borders, dashed upload dropzones |
| **Divider** | `--color-divider` | `#F1F5F9` | Internal card section separators |

### B.3 Semantic Feedback Colors

| Semantic Role | Text / Icon | Surface Fill | Border | Solid CTA / Badge |
|---|---|---|---|---|
| **Success** | `#166534` | `#F0FDF4` | `#BBF7D0` | `#16A34A` |
| **Warning** | `#92400E` | `#FFFBEB` | `#FDE68A` | `#D97706` |
| **Error / Danger** | `#991B1B` | `#FEF2F2` | `#FECACA` | `#DC2626` *(matches existing `error-state.html` `red-600`/`red-50`/`red-200`)* |
| **Info** | `#1E40AF` | `#EFF6FF` | `#BFDBFE` | `#2563EB` |

### B.4 Domain Status Color System `[Phase 1 v4.0 + Proposed Visual Assumption]`

Every status badge **must** display an uppercase or clear label (never color alone) and keep entity lifecycles visually distinct through contextual prefix/copy so Event statuses are never confused with Organizer, Reservation, Order, Payment, or Ticket statuses.

#### 1. Event Lifecycle Statuses (`events.status` — `FR-06`, §7.2)
| Status | Meaning in Phase 1 v4.0 | Fill | Text | Border | Indicator |
|---|---|---|---|---|---|
| `DRAFT` | Saved by approved organizer; not yet submitted | `#F1F5F9` | `#334155` | `#CBD5E1` | Neutral dashed dot |
| `PENDING_REVIEW` | Submitted; edits locked awaiting Admin review | `#EFF6FF` | `#1D4ED8` | `#BFDBFE` | Clock / pulse dot |
| `CHANGES_REQUESTED` | Admin requested corrections; organizer can edit & resubmit | `#FFFBEB` | `#B45309` | `#FDE68A` | Warning dot |
| `APPROVED` | Live for public browsing & ticket sales (`published_at` set) | `#F0FDF4` | `#15803D` | `#BBF7D0` | Solid green dot |
| `REJECTED` | Terminal rejection by Admin (reason recorded) | `#FEF2F2` | `#B91C1C` | `#FECACA` | Cross / red dot |
| `SUSPENDED` | Sales blocked; active holds cancelled; valid tickets suspended | `#FFF1F2` | `#9F1239` | `#FDA4AF` | Pause / rose-crimson badge |

#### 2. Organizer Approval Statuses (`organizer_profiles.approval_status` — `FR-03`, `FR-04`, §7.1)
| Status | Meaning in Phase 1 v4.0 | Fill | Text | Border |
|---|---|---|---|---|
| `PENDING` | Awaiting Admin review; blocked from event endpoints (`BR-01`) | `#FFFBEB` | `#92400E` | `#FDE68A` |
| `APPROVED` | Authorized to create, manage, and submit events | `#F0FDF4` | `#166534` | `#BBF7D0` |
| `REJECTED` | Rejected with `rejection_reason`; may update & resubmit | `#FEF2F2` | `#991B1B` | `#FECACA` |

#### 3. Reservation Statuses (`reservations.status` — `FR-09`, §7.4)
| Status | Meaning in Phase 1 v4.0 | Fill | Text | Border |
|---|---|---|---|---|
| `ACTIVE` | Inventory held until `expires_at` (default 10m TTL) | `#ECFEFF` | `#0E7490` | `#A5F3FC` |
| `CONFIRMED` | Converted to confirmed order on verified `SUCCESS` | `#F0FDF4` | `#166534` | `#BBF7D0` |
| `EXPIRED` | Sweeper released `reserved_quantity` after `expires_at` | `#F1F5F9` | `#475569` | `#CBD5E1` |
| `CANCELLED` | Released by customer, payment failure, or event suspension | `#FEF2F2` | `#991B1B` | `#FECACA` |

#### 4. Order Statuses (`orders.status` — `FR-10`, `FR-11`, §7.4)
| Status | Meaning in Phase 1 v4.0 | Fill | Text | Border |
|---|---|---|---|---|
| `PENDING` | Checkout created; awaiting verified SkyPay payment | `#FFFBEB` | `#92400E` | `#FDE68A` |
| `CONFIRMED` | Payment verified; commission & tickets issued | `#F0FDF4` | `#166534` | `#BBF7D0` |
| `FAILED` | Terminal payment failure; reservation released | `#FEF2F2` | `#991B1B` | `#FECACA` |
| `CANCELLED` | Cancelled prior to confirmation; reservation released | `#F1F5F9` | `#475569` | `#CBD5E1` |
| `EXPIRED` | Linked reservation expired before payment verification | `#F1F5F9` | `#64748B` | `#CBD5E1` |
| `REFUND_REQUIRED` | Payment `SUCCESS` arrived on suspended event or sold-out late expiry; requires Admin manual resolution | `#FFF7ED` | `#9A3412` | `#FDBA74` |
| `REFUNDED` | Admin recorded manual refund resolution; linked tickets `CANCELLED` | `#F5F3FF` | `#5B21B6` | `#DDD6FE` |

#### 5. Payment Statuses (`payments.status` — `FR-11`, §7.4)
| Status | Meaning in Phase 1 v4.0 | Fill | Text | Border |
|---|---|---|---|---|
| `INITIATING` | Persisted before SkyPay HTTP call | `#EFF6FF` | `#1E40AF` | `#BFDBFE` |
| `PENDING` | SkyPay checkout session created (`checkout_url` active) | `#FFFBEB` | `#92400E` | `#FDE68A` |
| `INITIATION_UNKNOWN` | Network timeout on SkyPay initiation; hold preserved until `POST /payments/:id/verify` | `#FFF7ED` | `#C2410C` | `#FDBA74` |
| `SUCCESS` | Authoritatively verified by SkyPay server-to-server check | `#F0FDF4` | `#166534` | `#BBF7D0` |
| `FAILED` | Gateway rejected or verification returned failure | `#FEF2F2` | `#991B1B` | `#FECACA` |
| `CANCELLED` | Customer/session cancelled at gateway | `#F1F5F9` | `#475569` | `#CBD5E1` |

#### 6. Ticket Statuses (`tickets.status` — `FR-12`, §7.4)
| Status | Meaning in Phase 1 v4.0 | Fill | Text | Border |
|---|---|---|---|---|
| `VALID` | Active electronic ticket eligible for entrance check-in | `#F0FDF4` | `#166534` | `#BBF7D0` |
| `USED` | Checked in atomically at event entrance (`checked_in_at` set) | `#EFF6FF` | `#1E40AF` | `#BFDBFE` |
| `SUSPENDED` | Temporarily invalidated while parent event is `SUSPENDED` | `#FFF1F2` | `#9F1239` | `#FDA4AF` |
| `CANCELLED` | Permanently voided (e.g., order `REFUNDED`) | `#FEF2F2` | `#991B1B` | `#FECACA` |

#### 7. Account & Rule Active Flags (`users.is_active`, `ticket_categories.is_active`, `commission_rules.is_active`)
- **Active (`true`):** Fill `#F0FDF4`, Text `#166534`, Border `#BBF7D0` (`Active`)
- **Inactive / Deactivated (`false`):** Fill `#F1F5F9`, Text `#475569`, Border `#CBD5E1` (`Inactive` / `Deactivated`)

### B.5 Tailwind CSS v4 `@theme` Token Snippet (`frontend/src/styles.css`) `[Proposed Visual Assumption]`

Because the Angular workspace uses Tailwind CSS v4 (`@tailwindcss/postcss`), design tokens are defined directly in `frontend/src/styles.css` using `@theme`:

```css
@import "tailwindcss";

@theme {
  /* Brand & Action */
  --color-brand-primary: #0F2A4A;
  --color-brand-primary-hover: #163A66;
  --color-brand-action: #1D4ED8;
  --color-brand-action-hover: #1E40AF;
  --color-brand-accent: #0D9488;
  --color-brand-tint: #EFF6FF;

  /* Backgrounds & Surfaces */
  --color-bg-canvas: #F8FAFC;
  --color-bg-auth: #F1F5F9;
  --color-surface-card: #FFFFFF;
  --color-surface-subtle: #F1F5F9;
  --color-surface-sidebar: #FFFFFF;

  /* Text Hierarchy */
  --color-text-primary: #0F172A;
  --color-text-secondary: #475569;
  --color-text-muted: #64748B;
  --color-text-inverse: #FFFFFF;

  /* Borders & Dividers */
  --color-border-subtle: #E2E8F0;
  --color-border-strong: #CBD5E1;
  --color-divider: #F1F5F9;

  /* Typography */
  --font-sans: 'Inter', system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
  --font-mono: 'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
}
```

---

## 4. Section C — Typography `[Proposed Visual Assumption]`

### C.1 Font Families
- **Primary Sans-Serif (`--font-sans`):** `'Inter', system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif` — neutral legibility at dense table sizes (`13px–14px`) and clean display proportions.
- **Monospace (`--font-mono`):** `'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace` — used strictly for `ticket_number`, `order_number`, `payment_reference`, `provider_reference`, `request_id` (already present in `error-state.html`), `ip_address`, and UUID excerpts.
- *Frontend Note:* Currently `frontend/src/index.html` has no custom font `<link>`. Self-hosting or loading `Inter` and `JetBrains Mono` in Phase 10 (with system fallbacks) preserves zero blocking layout shifts.

### C.2 Type Scale & Hierarchy

| Role | Desktop Size / Line Height | Mobile Size / Line Height | Weight | Tracking | Usage |
|---|---|---|---|---|---|
| **Display / Hero** | `36px / 44px` (`2.25rem`) | `28px / 34px` (`1.75rem`) | `700` | `-0.02em` | Public Events landing hero headline |
| **H1 (Page Title)** | `24px / 32px` (`1.5rem`) | `20px / 28px` (`1.25rem`) | `700` | `-0.015em` | Portal page headers, Event Detail title |
| **H2 (Section)** | `18px / 26px` (`1.125rem`) | `16px / 24px` (`1rem`) | `600` | `-0.01em` | Card group titles, form sections, report headings |
| **H3 (Card / Subhead)** | `16px / 24px` (`1rem`) | `15px / 22px` | `600` | `0` | Event card titles, modal titles, `error-state` / `empty-state` headings |
| **KPI Metric Value** | `28px / 34px` (`1.75rem`) | `22px / 28px` | `700` | `-0.02em` + `tabular-nums` | Dashboard KPI primary numbers & ETB totals |
| **Body Default** | `14px / 22px` (`0.875rem`) | `14px / 22px` | `400` | `0` | Standard paragraphs, descriptions, alert body |
| **Body Large** | `16px / 26px` (`1rem`) | `15px / 24px` | `400` | `0` | Event detail descriptions (`events.description`) |
| **Table / Control Text** | `13px / 20px` (`0.8125rem`) | `13px / 20px` | `400–500` | `0` + `tabular-nums` | Table cells, filter inputs, pagination |
| **Form Label / Badge** | `12px / 16px` (`0.75rem`) | `12px / 16px` | `600` | `+0.01em` | Input labels, table column headers (`uppercase` optional at `11px–12px`), status pills |
| **Monospace Code / ID** | `12px / 16px` (`0.75rem`) | `12px / 16px` | `500` | `0` | `ORD-...`, `PAY-...`, `TKT-...`, `request_id` |

---

## 5. Section D — Layout and Navigation

### D.1 Portal Shells & Navigation Patterns

#### 1. Authentication Portal (`/auth/*`)
- **Shell:** Minimal centered layout (`min-h-screen bg-slate-100`) with DAFTECH wordmark header link back to `/events`, centered card (`max-w-md` / `440px`, `p-6 sm:p-8`, `rounded-xl border border-slate-200 bg-white shadow-sm`), and no sidebar.
- **Navigation:** Simple tab/link toggle between **Sign In** and **Create Account** (allowing `CUSTOMER` or `ORGANIZER` role selection only—never `ADMIN`, per `FR-01`), plus link back to Browse Events (`/events`).

#### 2. Public & Customer Portal (`/events/*`, `/customer/*`)
- **Top Navigation (`64px` fixed/sticky, `bg-white border-b border-slate-200`):**
  - Left: DAFTECH brand mark + **Browse Events** (`/events`).
  - Center/Right (Desktop `>= 1024px`):
    - Public/Unauthenticated: **Sign In** (`/auth/login`) + **Create Account** (`/auth/register`).
    - Authenticated `CUSTOMER`: **My Orders** (`/customer/orders`), **My Tickets** (`/customer/tickets`), **Notification Bell** with unread count badge (`/customer/notifications`, `FR-16`), and **Profile Dropdown** (`/customer/profile` + Logout).
    - Authenticated `ORGANIZER` / `ADMIN` browsing public events: Quick button **Go to Organizer Portal** / **Go to Admin Portal** + Logout.
  - Mobile (`< 1024px`): Hamburger toggle opening a slide-down or slide-over menu; Notification bell stays directly visible in the top bar.
- **Content Width:** `max-w-7xl` (`1280px`) centered container with `px-4 sm:px-6 lg:px-8` horizontal padding and `py-6 lg:py-8` vertical rhythm.
- **Breadcrumbs:** Shown on Event Detail (`/events/:id`), Checkout (`/customer/checkout/:reservationId`), and Ticket Detail (`/customer/tickets/:id`) — e.g., `Events / Concert / Event Name`.

#### 3. Organizer Portal (`/organizer/*`)
- **Shell:** Desktop-first workspace with a persistent left sidebar (`260px` wide on `lg+`, collapsible drawer on `< 1024px`) and a `64px` top bar containing: mobile drawer trigger, breadcrumbs, **Notification Bell** (`/organizer/notifications`), and account menu (`full_name`, Organizer status badge, Logout).
- **Approval-Aware Navigation (`BR-01`, `DEC-18`, `approvedOrganizerGuard`):**
  - **When `approval_status` is `PENDING` or `REJECTED` (or no profile created yet):**
    - Active accessible items: **Organizer Profile & Verification** (`/organizer/profile`), **Notifications** (`/organizer/notifications`).
    - Restricted items (**Events**, **Sales**, **Reports**, **Ticket Verification**) are hidden or visibly locked with an explanatory tooltip/banner (`Your organization must be approved before creating events or viewing sales`). A prominent top status banner on `/organizer/dashboard` and `/organizer/profile` explains `PENDING` review status or displays `rejection_reason` with a resubmit flow (`FR-03`).
  - **When `approval_status = 'APPROVED'`:**
    - Full sidebar items:
      1. **Dashboard** (`/organizer/dashboard`)
      2. **My Events** (`/organizer/events`) — sub-action `+ Create Event` (`/organizer/events/new`)
      3. **Sales & Transactions** (`/organizer/sales`)
      4. **Entrance Check-In** (`/organizer/verify-tickets`) *(highlighted for quick mobile/tablet access)*
      5. **Reports** (`/organizer/reports`)
      6. **Organization Profile** (`/organizer/profile`)
      7. **Notifications** (`/organizer/notifications`)
- **Content Width:** Fluid workspace up to `max-w-[1440px]` inside main pane with `24px` (`p-6`) desktop padding and `16px` (`p-4`) mobile padding.

#### 4. Admin Portal (`/admin/*`)
- **Shell:** Identical desktop-first workspace architecture (`260px` sidebar + `64px` top bar + `max-w-[1440px]` main canvas) with a subtle `Admin` role chip in the sidebar header so administrators never confuse Admin views with Organizer views.
- **Sidebar Items:**
  1. **Dashboard** (`/admin/dashboard`)
  2. **Users** (`/admin/users`)
  3. **Organizers** (`/admin/organizers`) *(shows pending count badge from dashboard/list)*
  4. **Events** (`/admin/events`) *(shows pending review count badge)*
  5. **Transactions & Refunds** (`/admin/transactions`) *(houses payment monitoring & `REFUND_REQUIRED` queue)*
  6. **Commission Rules** (`/admin/commissions`)
  7. **Reports** (`/admin/reports`) *(all 8 SRS reports)*
  8. **Audit Logs** (`/admin/audit-logs`)
  9. **Notifications** (`/admin/notifications`)

### D.2 Standard Page Header & Mobile Behavior
- **Page Header Pattern:** Left side displays optional breadcrumb trail + `H1` page title + short 1-line subtitle or entity status pill. Right side displays `gap-3` action slot (e.g., primary CTA `+ Create Event`, export dropdown, or secondary filter toggle), stacking cleanly below the title on `< 640px`.
- **Mobile Behavior (`< 768px`):**
  - Admin/Organizer tables switch to horizontal scroll inside a bordered container with sticky first column OR compact stacked cards for key Customer lists (`/customer/orders`, `/customer/tickets`).
  - Event Detail ticket selector renders a sticky bottom bar showing selected quantity + total in `ETB` + `Reserve Tickets` CTA.
  - Entrance Check-In (`/organizer/verify-tickets`) locks into a single-column mobile-optimized scanner layout with oversized touch buttons (`min-h-12`).

---

## 6. Section E — Shared Components `[Frontend Audit + Proposed Visual Assumption]`

| Component | Visual & Behavioral Specification |
|---|---|
| **Buttons** | `rounded-lg font-medium text-sm transition focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-offset-2`. Variants: **Primary** (`bg-[#1D4ED8] text-white hover:bg-[#1E40AF]`), **Secondary** (`bg-slate-100 text-slate-900 hover:bg-slate-200`), **Outline** (`border border-slate-300 bg-white text-slate-700 hover:bg-slate-50`), **Danger** (`bg-red-600 text-white hover:bg-red-700` — matches `error-state.html`), **Ghost** (`text-slate-600 hover:bg-slate-100`). Sizes: `sm` (`h-8 px-3`), `md` (`h-10 px-4`), `lg` (`h-11 px-5` / mobile `min-h-11`). Disabled state: `opacity-50 cursor-not-allowed`. Loading state: inline `16px` spinner + disabled interaction. |
| **Form Controls** | `h-10 rounded-lg border border-slate-300 bg-white px-3 text-sm text-slate-900 placeholder:text-slate-400 focus:border-[#1D4ED8] focus:ring-2 focus:ring-[#1D4ED8]/20`. Required fields marked with `*` (`aria-required="true"`). Password fields include show/hide toggle and enforce `8–72` byte hint (`FR-01`). File dropzones show dashed border (`border-dashed border-slate-300 bg-slate-50`), explicit accepted MIME types & max size (`PDF/JPEG/PNG <= 10 MB` for legal docs; `JPEG/PNG/WEBP <= 5 MB`, max `5` images for event gallery). |
| **Validation Messages** | Inline error directly below control (`text-xs text-red-700 mt-1`, input gets `border-red-500` + `aria-invalid="true"`). Server `400`/`422` `{ error: { code, message, details } }` maps field-level `details` onto controls and shows form-level summary banner (`role="alert"`) when unmapped. |
| **Cards** | `rounded-xl border border-slate-200 bg-white shadow-xs` with `p-5 sm:p-6` padding and optional `border-b border-slate-100` header strip. |
| **Tables** | Contained inside `rounded-xl border border-slate-200 bg-white overflow-hidden` with `overflow-x-auto`. Header: `bg-slate-50 text-xs font-semibold uppercase tracking-wide text-slate-600 border-b border-slate-200`. Rows: `border-b border-slate-100 hover:bg-slate-50/70 min-h-12`. Numeric/monetary columns right-aligned with `tabular-nums`; ID columns in `font-mono`. |
| **Pagination** | Footer bar aligned to Phase 1 §9.3 `{ page, limit, total, total_pages }`: left shows `Showing X–Y of Z`, right shows `Previous`, numbered page pills (max 5 visible + ellipsis), and `Next`, with `min-h-9 min-w-9` buttons. |
| **Search & Filters** | Horizontal toolbar (`flex flex-wrap items-end gap-3`) above grids/tables: search input with magnifying glass icon & clear (`×`) button, dropdown filters (`category`, `status`, `role`, `scope_type`), `from` / `to` date inputs, and explicit `Apply` / `Reset` actions. |
| **Dialogs & Modals** | Centered overlay (`bg-slate-900/50 backdrop-blur-[1px]`), dialog surface (`max-w-lg w-full rounded-xl bg-white p-6 shadow-xl`), `aria-modal="true"`, Escape & close-button support. Destructive or state-changing Admin modals (`Reject`, `Request Changes`, `Suspend`, `Resolve Refund`, `Deactivate User`) display a clear impact summary and require non-empty reason/comments before enabling confirm CTA. |
| **Dropdowns** | `rounded-lg border border-slate-200 bg-white py-1 shadow-lg`, `min-w-44`, keyboard arrow + Escape navigation, `min-h-9` menu items with clear danger separation for destructive actions (`Logout`, `Cancel`, `Deactivate`). |
| **Tabs** | Underline tabs (`border-b border-slate-200`) for page-level sections (e.g., Event Edit: `Details` / `Ticket Categories` / `Images` / `Legal Docs`; Reports switcher) and segmented pill tabs (`bg-slate-100 p-1 rounded-lg`) for scoped views (e.g., Commission Rules: `Global` / `Organizer` / `Event`). |
| **Status Badges** | Pill (`rounded-full px-2.5 py-0.5 text-xs font-semibold border inline-flex items-center gap-1.5 whitespace-nowrap`) using the Section B.4 palette + `6px` status dot or crisp icon. |
| **Notifications & Alerts** | **Toasts:** Top-right (`bottom-right` on mobile) dismissible alerts mapped from `errorInterceptor` (including `request_id` on server errors). **Inline Banners:** Full-width rounded alerts (`rounded-xl border p-4`) for blocking gates (`PENDING` organizer, `CHANGES_REQUESTED` review comments, `SUSPENDED` event notice, `REFUND_REQUIRED` order notice). **Notification Center:** Top-bar bell popover + `/notifications` list showing unread highlight tint (`bg-blue-50/50`), title, message, relative timestamp, and `Mark as read` button (`PATCH /notifications/:id/read`). |
| **Loading States** | Reuse existing `<app-loading-state [message]="..." />` (`loading-state.html`: centered spinner `border-gray-200 border-t-blue-600`, `role="status"`, `aria-live="polite"`) for view loads; add skeleton cards/table rows (`animate-pulse bg-slate-200 rounded`) for structured lists where appropriate. *(Note: Phase 2 `gray-*` classes will be aligned to `slate-*` in Phase 10.)* |
| **Error States** | Reuse existing `<app-error-state [title]="..." [message]="..." [requestId]="..." (retry)="..." />` (`error-state.html`: `border-red-200 bg-red-50`, `!` badge, monospace `Request ID`, `Try Again` red button, `role="alert"`). *(Note: Phase 2 `gray-*` text classes will be aligned to `slate-*` in Phase 10.)* |
| **Empty States** | Reuse existing `<app-empty-state [title]="..." [description]="...">` (`empty-state.html`: `border-dashed border-gray-300 bg-gray-50`, icon circle, title, description, `<ng-content />` action slot for CTA like `Browse Events` or `Create Event`). *(Note: Phase 2 `gray-*` classes will be aligned to `slate-*` in Phase 10.)* |
| **Iconography** | Standardize on **Lucide SVG icons** (`stroke-width="1.75"`, `stroke="currentColor"`, `fill="none"`, `stroke-linecap="round"`, `stroke-linejoin="round"`). Sizes: `16px` (`w-4 h-4`) in buttons/inputs/badges, `20px` (`w-5 h-5`) in sidebar/top-bar navigation, and `24px` (`w-6 h-6`) in empty states and modal headers. Stitch exports embed inline Lucide SVGs; Angular Phase 10 may use inline SVGs or install `lucide-angular` later. |

---

## 7. Section F — Domain-Specific Components

All domain components strictly reflect Phase 1 v4.0 entities, rules, and constraints:

1. **Event Cards & Event Galleries (`FR-05`, `FR-07`):**
   - **Public Event Card:** `16:9` aspect-ratio cover image (`is_primary` promotional image, fallback geometric brand placeholder if none), category chip (`CONCERT`, `FESTIVAL`, `EXHIBITION`, `SPORTS`, `CONFERENCE`, `OTHER`), `start_date` pill, `location`, event `name`, starting ticket price (`From ETB X.XX`), and availability cue (`Available` / `Low Stock` / `Sold Out`).
   - **Event Detail Gallery:** Primary hero image + thumbnail strip (up to 5 promotional images). Private `event_documents` are **never** rendered or linked in public views.
2. **Ticket Category & Package Selection (`FR-05`, `FR-07`, `FR-09`):**
   - Each active category (`is_active = TRUE`) renders as a selectable row/card showing: **Category Name** (`Normal`, `VIP`, `VVIP`, or custom), **Ticket Package Benefits** (`ticket_categories.description` — mandatory in SRS §4.2), **Price** (`ETB X.XX`), **Available Quantity** (`total_quantity - sold_quantity - reserved_quantity`), and a `+`/`-` quantity stepper bounded strictly by `0..available_quantity`.
   - Inactive categories (`is_active = FALSE`) are hidden publicly; in Organizer view they display an `Inactive` badge with `sold_quantity` preserved (`DEC-31`).
   - Multi-category selection summarizes selected lines + total amount in `ETB` before submitting `POST /api/v1/reservations`. Events with `start_date <= NOW()` disable purchasing (`BR-02`).
3. **Available Ticket Quantities (`FR-08`):**
   - Public view shows numeric remaining count (or `Sold Out` when `available_quantity === 0`).
   - Organizer/Admin views show full breakdown: `Total`, `Sold`, `Reserved`, `Available` (`Available = Total - Sold - Reserved`), plus event-level allocation bar (`SUM(total_quantity) / events.capacity`) alerting if allocation approaches `events.capacity` (`BR-03`).
4. **Reservation Countdown Timer (`FR-09`, `BR-04`):**
   - Displayed prominently in `/customer/checkout/:reservationId` as a sticky banner driven by `reservation.expires_at` (default `RESERVATION_TTL_MINUTES=10`, `[Assumption]`/`UR-02`).
   - Visual progression: Calm teal/blue (`> 2:00` remaining) -> Amber warning (`<= 2:00`) -> Expired state (`00:00`) disabling checkout/payment actions and offering a single CTA back to the event to create a fresh reservation.
   - Includes explicit **Cancel Reservation** action (`DELETE /api/v1/reservations/:id`) releasing `reserved_quantity`.
5. **SkyPay Payment Interface (`FR-11`, `DEC-12`, `DEC-30`, `UR-01`):**
   - Checkout step 1 creates `PENDING` order (`POST /reservations/:id/checkout`), then step 2 initiates SkyPay (`POST /payments` with client-generated `Idempotency-Key` locked against double-clicks).
   - **State-Accurate UX:**
     - `INITIATING`: Disables Pay button with `"Contacting SkyPay..."` spinner.
     - `PENDING`: Presents SkyPay `checkout_url` launch/redirect and a post-return **Verify Payment Status** button (`POST /payments/:id/verify`), explicitly informing the customer that ticket issuance occurs only after server-side confirmation (`BR-05`).
     - `INITIATION_UNKNOWN` (gateway timeout): Amber reconciliation card preserving the order/hold view and offering **Check Payment Status** (`POST /payments/:id/verify`) with `payment_reference` visible.
     - `FAILED` / `CANCELLED`: Clear failure banner stating that reserved tickets were immediately released (`BR-07`), with CTA to start a new reservation on the event page.
     - *(Note `UR-01`: Exact hosted redirect vs. embedded SkyPay checkout layout awaits official SkyPay docs; design assumes redirect/new-tab `checkout_url` return flow with verification state view.)*
6. **Order Summaries (`FR-10`, `FR-11`):**
   - Displays `order_number`, order status badge (`PENDING`, `CONFIRMED`, `FAILED`, `CANCELLED`, `EXPIRED`, `REFUND_REQUIRED`, `REFUNDED`), event summary, line items (`category`, `quantity`, `unit_price`, `line_total`), `total_amount` in `ETB`, and expandable/tabular **Payment Attempts** (`payment_reference`, `provider_reference`, `amount`, `currency`, `status`, `verified_at`, `failure_reason`).
   - Orders in `REFUND_REQUIRED` display a clear advisory banner noting the payment was captured (`SUCCESS`) but could not be fulfilled (due to event suspension or late expiry sell-out) and is queued for administrative refund settlement.
7. **QR Ticket Display (`FR-12`, `DEC-07`):**
   - Card layout styled like a crisp digital pass: Top navy header (`DAFTECH` + Event Name + Ticket Status Badge `VALID` / `USED` / `SUSPENDED` / `CANCELLED`), Event Date/Time & Venue, Ticket Category (`VIP`, etc.), monospace `ticket_number`, and a **high-contrast pure `#FFFFFF` quiet-zone QR container** (`padding >= 16px`, dark `#0F172A` modules rendered from `qr_payload`) so phone scanners read reliably even if surrounding UI uses tinted backgrounds.
   - Primary action: **Download PDF Ticket** (`GET /my-tickets/:id/download` blob download). `SUSPENDED` / `CANCELLED` tickets dim the QR area and overlay a clear status banner so attendees do not attempt gate entry unknowingly.
8. **Ticket Verification Interface (`FR-12`, `DEC-15`):**
   - Located at `/organizer/verify-tickets` (mobile/tablet-first):
     - Event selector limited to Organizer's `APPROVED` events (or all `APPROVED` events for Admin).
     - Tab toggle: **Scan QR** (camera viewfinder) / **Manual Entry** (`ticket_number` or `qr_payload` text input + `Verify & Check In` submit).
     - Full-width instant result card:
       - `200 OK` (`VALID -> USED`): Bold `#F0FDF4` / `#16A34A` pass card displaying attendee ticket number, category, and `checked_in_at` timestamp, plus instant `"Scan Next Ticket"` reset.
       - `409` Already Used: Amber/Red alert showing previous `checked_in_at` time to prevent duplicate entry.
       - `409` Suspended / Cancelled / Non-Approved Event or `400`/`403`/`404` Tampered / Wrong Event: Distinct red rejection banner with exact server error message.
9. **Organizer Document Upload & Review (`FR-03`, `FR-04`):**
   - **Organizer side (`/organizer/profile`):** Organization form (`organization_name`, `organization_type`, `registration_number`, `contact_email`, `contact_phone`, `address`) + uploaded documents list (document type, file name, size, upload date, download link, delete button allowed only when `PENDING`/`REJECTED`) + upload dropzone (`PDF/JPEG/PNG <= 10 MB`).
   - **Admin side (`/admin/organizers` -> detail):** Split two-column review panel: Left shows organization profile & `approval_status` history; Right lists private `organizer_documents` with authenticated download buttons (`GET /admin/organizers/:id/documents/:docId`) and sticky **Approve** (`comments?`) / **Reject** (mandatory `reason`) action bar.
10. **Event Review & Approval Workflows (`FR-05`, `FR-06`):**
    - **Organizer Event Builder (`/organizer/events/new`, `/organizer/events/:id/edit`):** Multi-section form/tabs covering all 12 SRS fields (`name`, `category`, `description`, `start_date`, optional `end_date`, `location`, `capacity`, `ticket_categories`, `event_documents`, `event_images` with primary star selector).
    - Pre-submission readiness checklist shows green checkmarks for `>= 1 active ticket category` and `>= 1 legal document` before enabling `Submit for Review`.
    - Status-driven lock rules: `PENDING_REVIEW` shows read-only lock banner; `CHANGES_REQUESTED` displays Admin's `review_comments` banner at top; `APPROVED` with `sold + reserved > 0` locks core verified fields and category prices with lock icons explaining why (`FR-05`, `DEC-19`).
    - **Admin Event Review (`/admin/events` -> detail):** Displays event info, capacity allocation vs categories, promotional gallery, private legal permit downloads (`GET /events/:id/documents/:docId`), and state-valid review controls (`Approve`, `Request Changes`, `Reject` on `PENDING_REVIEW`; `Suspend` on `APPROVED`; `Unsuspend` on `SUSPENDED`).
11. **Commission Management (`FR-13`, `DEC-14`):**
    - Precedence explainer banner (`EVENT > ORGANIZER > GLOBAL` `[Assumption]` / `UR-05`) at top of `/admin/commissions`.
    - Rules table showing Scope (`GLOBAL`, `ORGANIZER`, `EVENT`), Target Name, Rate (`NUMERIC(5,2)` formatted `XX.XX%`), Active status, Created At, and Edit/Deactivate actions (blocking deactivation of the last active `GLOBAL` rule with an inline lock tooltip).
12. **Refund Resolution (`FR-11`, `DEC-33`):**
    - Filtered queue inside Admin Transactions (`/admin/transactions`, `GET /admin/orders?status=REFUND_REQUIRED`) highlighting `REFUND_REQUIRED` orders with payment reference, amount (`ETB`), customer info, and trigger cause (suspended event or sold-out late expiry).
    - **Record Manual Refund** modal (`POST /admin/orders/:id/resolve-refund`) explicitly noting that actual financial disbursement occurs externally via SkyPay merchant portal/bank (`DEC-21`), capturing mandatory `resolution_notes` and optional `external_refund_ref`.
13. **Audit Trail (`FR-18`, `DEC-32`):**
    - Read-only append-only table at `/admin/audit-logs` with filters (`entity_type`, `action`, `user_id`, `from`/`to` date range).
    - Table columns: Timestamp, Actor (`user_id`/name), Action badge, Entity Type + `entity_id` (`font-mono`), IP Address (`font-mono`), and expandable `Details` drawer rendering sanitized JSONB metadata cleanly.

---

## 8. Section G — Dashboard Visualization

### G.1 Charting Strategy
- Phase 1 v4.0 (§11, `DEC-01`) designates **Chart.js** alongside Angular and Tailwind CSS.
- **Audit Note:** `chart.js` is **not currently installed** in `frontend/package.json`. Visualizations below define Chart.js-compatible patterns (bar, doughnut/ring, line/area) with tabular data fallbacks so Stitch prototypes and Angular Phase 9/10 implementations stay aligned without installing packages prematurely.

### G.2 KPI Cards & Dashboard Content

| Portal | Required Metrics (`SRS §§4.8, 4.9`, `FR-14`, `FR-15`) |
|---|---|
| **Organizer Dashboard** (`/organizer/dashboard`) | Total Registered Events, Approved Events, Pending Events, Rejected / Changes-Requested Events; Total Tickets Sold & Available; Successful Transactions & Total Gross Sales Revenue (`ETB`); Platform Commission Deductions & Net Organizer Revenue (`ETB`); Ticket Sales by Category chart; Recent Transaction History table; Event Performance summary table. |
| **Admin Dashboard** (`/admin/dashboard`) | Total Registered Organizers & Pending Organizer Approvals; Total Registered, Pending, Approved, Rejected & Suspended Events; Total Customers & Tickets Sold; Successful vs. Failed Payments & Total Transaction Volume (`ETB`); Total Platform Commission (`ETB`); Top Organizer & Event Performance summary tables. |

### G.3 Shared Visualization Conventions
- **KPI Grid:** 4 columns on `xl` (`>= 1280px`), 2 columns on `md`, 1 column on mobile. Each KPI card displays: Label (`12px` muted), Primary Value (`28px` bold `tabular-nums`), and optional sub-breakdown (e.g., `12 Approved · 3 Pending`).
- **Revenue & Commission Breakdown:** Stacked/paired summary bar or 3-metric comparison strip (`Gross Revenue = Platform Commission + Organizer Net Revenue` in `ETB`), reinforcing `commission_amount + organizer_net_amount == gross_amount`.
- **Chart Palette & Legends:** Use accessible non-conflicting series colors (`#1D4ED8` Cobalt, `#0D9488` Teal, `#6366F1` Indigo, `#D97706` Amber, `#64748B` Slate), bottom or top-right crisp legends, currency-formatted tooltips (`ETB 12,450.00`), and light `#E2E8F0` horizontal gridlines only.
- **Date Filters & Report Tables:** Consistent `from` and `to` date pickers (+ quick presets: `Last 7 Days`, `Last 30 Days`, `This Month`, `All Time`) synchronized across dashboard endpoints (`?from=&to=`) and all 8 SRS reports (`organizers` [Admin only], `events`, `ticket-sales`, `transactions`, `revenue`, `commissions`, `ticket-availability`, `event-performance`).
- **Export Actions:** Paired `Export PDF` (`application/pdf`) and `Export Excel` (`application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`) buttons in report headers triggering `HttpClient` `blob` downloads with per-button loading indicators.

---

## 9. Section H — Localization `[Phase 1 v4.0 + Proposed Visual Assumption]`

- **Currency Formatting (`ETB`, `DEC-22`, `UR-02`):**
  - Default configurable platform currency is `ETB` (`DEFAULT_CURRENCY=ETB`), stored explicitly on `ticket_categories`, `orders`, `payments`, and `commission_records`.
  - **Proposed Display Convention:** Prefix with the 3-letter ISO currency code (`ETB 1,500.00`, `ETB 0.00` for free tiers) with 2 decimal places (`NUMERIC(12,2)`), comma thousands separator, and `tabular-nums` right alignment in tables and financial summaries. Always render the currency code returned by the API rather than hardcoding `$` or symbols.
- **Commission & Percentage Formatting:** `NUMERIC(5,2)` displayed with 2 decimals when fractional or clean percentage (`10.00%` or `10%` in badges, `10.00%` in financial/audit tables).
- **Dates & Times (`TIMESTAMPTZ`):**
  - Stored in UTC (`TIMESTAMPTZ`) in PostgreSQL and transmitted as ISO-8601 strings; formatted in the user's local browser timezone using Angular `DatePipe` / `Intl.DateTimeFormat`:
    - Event cards & headers: `MMM d, y · h:mm a` (e.g., `Aug 18, 2026 · 6:00 PM`) with local timezone abbreviation tooltip on detail views.
    - Financial & audit tables: `yyyy-MM-dd HH:mm` (`tabular-nums`) for compact scannability.
    - Reservation countdown: `mm:ss` (`09:42`).
- **Language & Scope Guardrail:** All UI copy is English; do not introduce Amharic/multi-language toggles or multi-currency switchers unless confirmed in future stakeholder requirements (`UR-02`).

---

## 10. Section I — Accessibility and Responsive Behavior

### I.1 Accessibility Standards (WCAG 2.1 AA)
- **Contrast:** All text tokens meet `>= 4.5:1` (`#0F172A` and `#475569` on `#FFFFFF`/`#F8FAFC`); large KPI numbers and UI borders meet `>= 3:1`. Status badges pair tint+border+text+icon so color is never the sole carrier of meaning.
- **Keyboard Navigation & Focus States:** Skip-to-main-content link on every shell; logical DOM tab order; `focus-visible:ring-2 focus-visible:ring-[#1D4ED8] focus-visible:ring-offset-2` across all buttons, links, inputs, and custom controls; focus-trapped modals returning focus to trigger element on close.
- **Semantic Structure:** Proper landmark regions (`<header>`, `<nav aria-label="...">`, `<main>`, `<aside>`), single `<h1>` per view, `<th scope="col">` on data tables, `<button type="button">` vs `<a routerLink>` strict separation.
- **Form Accessibility:** Explicit `<label for="...">` on every input, `aria-describedby` linking hint and error text, `aria-invalid="true"` on invalid controls, `role="alert"` on error banners (`error-state.html`), `role="status" aria-live="polite"` on loading spinners (`loading-state.html`) and reservation timer milestone announcements.

### I.2 Responsive Breakpoints & Touch Targets
Using Tailwind CSS v4 standard breakpoints:
- **Mobile (`< 640px`, default):** 1-column cards/forms, collapsible nav drawer, sticky checkout bar, full-width primary buttons (`min-h-11` / `44px` touch targets).
- **Tablet (`sm: 640px`, `md: 768px`):** 2-column event grid, 2-column KPI grid, tablet-friendly ticket verification split view.
- **Desktop (`lg: 1024px`, `xl: 1280px`):** 3-column public event grid, persistent `260px` Organizer/Admin sidebar, 4-column KPI grid, full multi-column tables and side-by-side document review layouts.
- **Touch Controls:** Minimum `44×44px` (`min-h-11 min-w-11`) interactive hit area on mobile views, quantity steppers (`+`/`-`), and all controls on `/organizer/verify-tickets`.

---

## 11. Portal Navigation Hierarchy & Screen Inventory

Routes explicitly defined in **Phase 1 v4.0 §10** are cited verbatim. Sub-views, detail views, or route variations required by `FR-01`–`FR-18` whose exact URL path is not specified in §10 are explicitly marked **`Pending implementation decision`** (note also that Phase 2 `frontend/src/app/app.routes.ts` currently wires only the 5 top-level lazy feature entry points `/auth`, `/events`, `/customer`, `/organizer`, `/admin` with placeholder `''` child routes).

### 11.1 Navigation Hierarchy Overview

```text
DAFTECH SPA
├── Authentication (/auth/*)
│   ├── Login
│   └── Register (Customer | Organizer)
├── Public / Customer Portal (/events/*, /customer/*)
│   ├── Events Discovery (/, /events)
│   ├── Event Detail & Ticket Selection (/events/:id)
│   ├── Checkout & SkyPay Payment (/customer/checkout/:reservationId)
│   ├── My Orders (/customer/orders) -> [Order Detail & Payment Verify: Pending route]
│   ├── My Tickets (/customer/tickets) -> Ticket Detail & QR (/customer/tickets/:id)
│   ├── Notifications (/customer/notifications)
│   └── Profile & Password (/customer/profile)
├── Organizer Portal (/organizer/*)
│   ├── Organizer Dashboard (/organizer/dashboard) [also hosts unapproved gate banner]
│   ├── Organization Profile & Legal Docs (/organizer/profile)
│   ├── My Events (/organizer/events) -> [Event Detail/Preview: Pending route]
│   ├── Create Event (/organizer/events/new)
│   ├── Edit Event & Media/Categories/Docs (/organizer/events/:id/edit)
│   ├── Sales & Transactions (/organizer/sales)
│   ├── Entrance Ticket Verification (/organizer/verify-tickets)
│   ├── Organizer Reports & Exports (/organizer/reports)
│   └── Notifications (/organizer/notifications)
└── Admin Portal (/admin/*)
    ├── Admin Dashboard (/admin/dashboard)
    ├── User Management (/admin/users)
    ├── Organizer Applications (/admin/organizers) -> [Application Detail & Docs: Pending route]
    ├── Event Review & Moderation (/admin/events) -> [Event Review Detail & Docs: Pending route]
    ├── Transactions & Refund Resolution (/admin/transactions)
    ├── Commission Rules (/admin/commissions)
    ├── System Reports & Exports (All 8 SRS Reports) (/admin/reports)
    ├── Audit Logs (/admin/audit-logs)
    └── Notifications (/admin/notifications)
```

### 11.2 Complete Screen Inventory

#### Portal 1: Authentication (`features/auth`)
| Screen Name | Portal | Purpose | FR IDs | Target Angular Route |
|---|---|---|---|---|
| **Login Screen** | Authentication | Email/password sign-in issuing in-memory JWT + `HttpOnly` refresh cookie (`POST /auth/login`); handles `401` invalid credentials and `403` deactivated user errors | `FR-01` | `/auth/login` *(Phase 1 §10; Phase 2 currently maps `/auth` -> `AuthPage`)* |
| **Registration Screen** | Authentication | Self-registration as `CUSTOMER` or `ORGANIZER` (`POST /auth/register`); enforces `8–72` byte password rule and blocks `ADMIN` role selection | `FR-01`, `FR-03` | `/auth/register` *(Phase 1 §10)* |

#### Portal 2: Public / Customer (`features/events`, `features/customer`)
| Screen Name | Portal | Purpose | FR IDs | Target Angular Route |
|---|---|---|---|---|
| **Public Events Discovery** | Public / Customer | Browse `APPROVED` events; keyword search (`q`) and filters (`category`, `date_from`, `date_to`, `location`); paginated event cards | `FR-07` | `/` (redirects to `/events`) and `/events` *(Phase 1 §10)* |
| **Public Event Detail & Ticket Selection** | Public / Customer | View event metadata, up to 5 promotional images, active ticket categories with package benefits (`description`), `ETB` prices, real-time `available_quantity`, quantity steppers, and `Reserve Tickets` CTA (prompts login if unauthenticated) | `FR-05`, `FR-07`, `FR-08`, `FR-09` | `/events/:id` *(Phase 1 §10)* |
| **Checkout & SkyPay Payment** | Customer | Displays active reservation countdown (`expires_at`), selected ticket breakdown, explicit Cancel Reservation button, `Proceed to Checkout` (`POST /reservations/:id/checkout`), SkyPay initiation (`POST /payments` with `Idempotency-Key`), and payment verification/reconciliation status (`POST /payments/:id/verify` for `PENDING` / `INITIATION_UNKNOWN`) | `FR-09`, `FR-10`, `FR-11` | `/customer/checkout/:reservationId` *(Phase 1 §10)* |
| **Customer Orders List** | Customer | Paginated list of customer's own orders (`GET /orders`) filterable by `status` (`PENDING`, `CONFIRMED`, `FAILED`, `CANCELLED`, `EXPIRED`, `REFUND_REQUIRED`, `REFUNDED`) | `FR-10`, `FR-11` | `/customer/orders` *(Phase 1 §10)* |
| **Customer Order Detail & Payment History** | Customer | View single order items, `total_amount` (`ETB`), payment attempts (`payment_reference`, `status`, `failure_reason`), manual `Verify Payment` trigger for `PENDING`/`INITIATION_UNKNOWN`, and `REFUND_REQUIRED`/`REFUNDED` status notice | `FR-10`, `FR-11` | **Pending implementation decision** *(not explicitly named in §10; e.g., `/customer/orders/:id` or drawer inside `/customer/orders`)* |
| **My Tickets List** | Customer | Paginated list of purchased electronic tickets (`GET /my-tickets`) filterable by event, showing status (`VALID`, `USED`, `SUSPENDED`, `CANCELLED`) and quick PDF download | `FR-12` | `/customer/tickets` *(Phase 1 §10)* |
| **Ticket Detail & QR Pass** | Customer | View single ticket details, high-contrast QR code rendered client-side from `qr_payload` (`GET /my-tickets/:id`), and download formatted PDF ticket (`GET /my-tickets/:id/download`) | `FR-12` | `/customer/tickets/:id` *(Phase 1 §10)* |
| **Customer Notifications** | Customer | View paginated notifications with unread badge (`GET /notifications`) and mark read (`PATCH /notifications/:id/read`) | `FR-16` | `/customer/notifications` *(Phase 1 §10)* |
| **Customer Profile & Password** | Customer | View/update `full_name`, `phone`, and change password (`GET/PATCH /auth/me`) | `FR-01` | `/customer/profile` *(Phase 1 §10)* |

#### Portal 3: Organizer (`features/organizer`)
| Screen Name | Portal | Purpose | FR IDs | Target Angular Route |
|---|---|---|---|---|
| **Organizer Dashboard** | Organizer | Isolated KPIs (`FR-14`), revenue/commission summary, category sales chart, recent transactions, event performance summary, date filter (`?from=&to=`); displays approval gate banner if `PENDING`/`REJECTED` | `FR-14`, `FR-03` | `/organizer/dashboard` *(Phase 1 §10; Phase 2 currently maps `/organizer` -> `OrganizerDashboard`)* |
| **Organization Profile & Legal Documents** | Organizer | Submit/update `organizer_profiles` (`POST /organizers`, `PUT /organizers/me`), upload/download/delete `organizer_documents` (`PDF/JPEG/PNG <= 10 MB`), view `approval_status` & `rejection_reason`, resubmit if `REJECTED` | `FR-03`, `FR-04` | `/organizer/profile` *(Phase 1 §10)* |
| **Organizer My Events List** | Organizer | List all own events across all 6 statuses (`DRAFT`..`SUSPENDED`) with status filter, `review_comments` / `suspension_reason` indicators, and quick actions (Edit, Submit, Verify Tickets) | `FR-05`, `FR-06` | `/organizer/events` *(Phase 1 §10)* |
| **Create Event** | Organizer (`APPROVED`) | Create `DRAFT` event with core SRS fields (`name`, `category`, `description`, `start_date`, optional `end_date`, `location`, `capacity`) | `FR-05` | `/organizer/events/new` *(Phase 1 §10)* |
| **Edit Event, Categories, Media & Docs** | Organizer (`APPROVED`) | Manage event metadata (respecting `PENDING_REVIEW` and post-approval sales locks), ticket categories (`POST`/`PATCH`/`DELETE` soft vs hard delete), promotional images (max 5, primary flag), legal docs, and `Submit for Review` (`>=1` active category & `>=1` doc) | `FR-05`, `FR-06`, `FR-08` | `/organizer/events/:id/edit` *(Phase 1 §10)* |
| **Organizer Event Detail / Summary** | Organizer (`APPROVED`) | Read-only event status, capacity breakdown, and review/suspension history view (especially when `PENDING_REVIEW` or `SUSPENDED`) | `FR-05`, `FR-06` | **Pending implementation decision** *(not explicitly named in §10; e.g., `/organizer/events/:id` or read-only mode of `/organizer/events/:id/edit`)* |
| **Organizer Sales & Transactions** | Organizer (`APPROVED`) | Isolated view of own event orders, successful/failed payment activity, gross sales, commission deductions, and net earnings | `FR-14`, `FR-17` | `/organizer/sales` *(Phase 1 §10)* |
| **Entrance Ticket Verification** | Organizer (`APPROVED`) | Mobile/tablet-friendly QR scanner & manual `ticket_number`/`qr_payload` check-in (`POST /organizer/events/:id/tickets/verify`) transitioning `VALID -> USED` with clear pass/duplicate/invalid feedback | `FR-12` | `/organizer/verify-tickets` *(Phase 1 §10)* |
| **Organizer Reports & Exports** | Organizer (`APPROVED`) | Run date-filtered (`from`, `to`, `event_id`) SRS reports #2–#8 scoped to own events and export `PDF` or `XLSX` | `FR-17` | `/organizer/reports` *(Phase 1 §10)* |
| **Organizer Notifications** | Organizer | View approval/rejection, event review/suspension, and purchase notifications; mark read | `FR-16` | `/organizer/notifications` *(Phase 1 §10)* |

#### Portal 4: Admin (`features/admin`)
| Screen Name | Portal | Purpose | FR IDs | Target Angular Route |
|---|---|---|---|---|
| **Admin Dashboard** | Admin | Platform-wide KPIs (`FR-15`), organizer/event status counts, payment volume & commission totals, date-range filter, and top organizer/event summaries | `FR-15` | `/admin/dashboard` *(Phase 1 §10; Phase 2 currently maps `/admin` -> `AdminDashboard`)* |
| **User Management** | Admin | List, search (`q`), filter (`role`, `is_active`) all platform users (`GET /admin/users`); activate/deactivate accounts (`PATCH /admin/users/:id/status`) with self-deactivation guard | `FR-02` | `/admin/users` *(Phase 1 §10)* |
| **Organizer Applications Queue** | Admin | List/filter `organizer_profiles` (`PENDING`, `APPROVED`, `REJECTED`), review profile details & private `organizer_documents`, and Approve / Reject (mandatory reason) | `FR-04` | `/admin/organizers` *(Phase 1 §10)* |
| **Organizer Application Detail** | Admin | Dedicated or drawer detail workspace for reviewing an organizer's contact info, uploaded documents, and review history | `FR-04` | **Pending implementation decision** *(not explicitly named in §10; e.g., `/admin/organizers/:id` or detail drawer inside `/admin/organizers`)* |
| **Event Review & Moderation Queue** | Admin | List/filter all events (`status`, `organizer_id`, `category`), inspect details/capacity/images/private legal permits, and execute `Approve`, `Request Changes`, `Reject`, `Suspend`, or `Unsuspend` | `FR-06` | `/admin/events` *(Phase 1 §10)* |
| **Admin Event Review Detail** | Admin | Dedicated or drawer workspace inspecting all 12 event fields, ticket categories, legal document downloads, and state-transition review modal controls | `FR-06` | **Pending implementation decision** *(not explicitly named in §10; e.g., `/admin/events/:id` or detail drawer inside `/admin/events`)* |
| **Transactions & Refund Resolution** | Admin | Monitor platform payment statuses (`INITIATING`, `PENDING`, `INITIATION_UNKNOWN`, `SUCCESS`, `FAILED`, `CANCELLED`), trigger server verification (`POST /payments/:id/verify`), filter `REFUND_REQUIRED` orders (`GET /admin/orders`), and record manual refund resolution (`POST /admin/orders/:id/resolve-refund`) | `FR-11`, `FR-15` | `/admin/transactions` *(Phase 1 §10; dedicated `/admin/orders` sub-route if split is **Pending implementation decision**)* |
| **Commission Rules Management** | Admin | List, create, and update `GLOBAL`, `ORGANIZER`, and `EVENT` commission rules (`FR-13`); display precedence (`EVENT > ORGANIZER > GLOBAL`) and block deactivating last active `GLOBAL` rule | `FR-13` | `/admin/commissions` *(Phase 1 §10)* |
| **System Reports & Exports** | Admin | Run all 8 SRS reports (`organizers`, `events`, `ticket-sales`, `transactions`, `revenue`, `commissions`, `ticket-availability`, `event-performance`) with `from`/`to`, `organizer_id`, `event_id` filters and `PDF`/`XLSX` export | `FR-17` | `/admin/reports` *(Phase 1 §10)* |
| **Audit Logs Viewer** | Admin | Query append-only `audit_logs` (`entity_type`, `action`, `user_id`, `from`, `to`) with expandable JSONB `details` inspection | `FR-18` | `/admin/audit-logs` *(Phase 1 §10)* |
| **Admin Notifications** | Admin | View platform operational notifications (e.g., `REFUND_REQUIRED` alerts) and mark read | `FR-16` | `/admin/notifications` *(Phase 1 §10)* |

### 11.3 Stitch Generation Plan (Condensed Screen Inventory)

To avoid duplicating shared layouts while maintaining 100% functional coverage of the 32 inventory rows above, Stitch screen generation is consolidated into **26 screens across 5 batches** (with Organizer and Admin top-bar profile menus also linking to the shared `Account Profile & Password` view for `FR-01`):

- **Condensation Rules Applied:**
  1. **Shared Notification Center (`-2` screens):** 1 layout covers `/customer/notifications`, `/organizer/notifications`, and `/admin/notifications` (rendered within the active portal shell).
  2. **Unified Event Builder (`-2` screens):** Combines Create Event (`/organizer/events/new`), Edit Event (`/organizer/events/:id/edit`), and Read-Only Event Detail into 1 tabbed screen (`Details`, `Ticket Categories`, `Images`, `Legal Docs`) displaying pre-submission readiness checks and `PENDING_REVIEW` / post-approval lock states.
  3. **Customer Order Detail Drawer (`-1` screen):** Customer Order Detail & Payment History renders as a slide-over drawer inside `/customer/orders`.
  4. **Shared Role-Scoped Reports & Exports (`-1` screen):** 1 Report Viewer layout covers both Organizer Reports (reports #2–#8 scoped to own events) and Admin Reports (all 8 SRS reports with `organizer_id` filter).
  5. **Dedicated Admin Split-Panel Review Pages:** Keeps dedicated split-panel screens for **Admin Organizer Review Detail** and **Admin Event Review Detail** so legal document inspection sits cleanly beside metadata and review actions.
  6. **Shared Account Profile & Password (`FR-01`):** Serves `/customer/profile` and is linked from the top-bar account menu in both Organizer and Admin portals.

| Batch | Screen Slug | Portal / Scope | Inventory Rows Covered |
|---|---|---|---|
| **Batch 1** | `auth-login` | Authentication | Login Screen (`/auth/login`) |
| **Batch 1** | `auth-register` | Authentication | Registration Screen (`/auth/register`) |
| **Batch 2** | `public-events-discovery` | Public / Customer | Public Events Discovery (`/`, `/events`) |
| **Batch 2** | `public-event-detail` | Public / Customer | Public Event Detail & Ticket Selection (`/events/:id`) |
| **Batch 2** | `customer-checkout-skypay` | Customer | Checkout & SkyPay Payment (`/customer/checkout/:reservationId`) |
| **Batch 2** | `customer-orders` | Customer | Customer Orders List (`/customer/orders`) + Order Detail Slide-Over Drawer |
| **Batch 2** | `customer-tickets` | Customer | My Tickets List (`/customer/tickets`) |
| **Batch 2** | `customer-ticket-qr` | Customer | Ticket Detail & QR Pass (`/customer/tickets/:id`) |
| **Batch 3** | `shared-notification-center` | Shared (Customer / Organizer / Admin) | Customer, Organizer & Admin Notifications |
| **Batch 3** | `shared-account-profile` | Shared (Customer / Organizer / Admin) | Customer Profile (`/customer/profile`) + Organizer/Admin top-bar Account Profile & Password (`FR-01`) |
| **Batch 4** | `organizer-dashboard` | Organizer | Organizer Dashboard (`/organizer/dashboard`, including `PENDING`/`REJECTED` gate banner variant) |
| **Batch 4** | `organizer-profile-docs` | Organizer | Organization Profile & Legal Documents (`/organizer/profile`) |
| **Batch 4** | `organizer-events-list` | Organizer | Organizer My Events List (`/organizer/events`) |
| **Batch 4** | `organizer-event-builder` | Organizer | Unified Event Builder (Create, Edit, Read-Only Detail + tabs & lock/readiness states) |
| **Batch 4** | `organizer-sales` | Organizer | Organizer Sales & Transactions (`/organizer/sales`) |
| **Batch 4** | `organizer-verify-tickets` | Organizer | Entrance Ticket Verification (`/organizer/verify-tickets`) |
| **Batch 5** | `admin-dashboard` | Admin | Admin Dashboard (`/admin/dashboard`) |
| **Batch 5** | `admin-users` | Admin | User Management (`/admin/users`) |
| **Batch 5** | `admin-organizers-queue` | Admin | Organizer Applications Queue (`/admin/organizers`) |
| **Batch 5** | `admin-organizer-review-detail` | Admin | Admin Organizer Review Detail (dedicated split-panel legal doc inspection) |
| **Batch 5** | `admin-events-queue` | Admin | Event Review & Moderation Queue (`/admin/events`) |
| **Batch 5** | `admin-event-review-detail` | Admin | Admin Event Review Detail (dedicated split-panel legal doc inspection) |
| **Batch 5** | `admin-transactions-refunds` | Admin | Transactions & Refund Resolution (`/admin/transactions`) |
| **Batch 5** | `admin-commissions` | Admin | Commission Rules Management (`/admin/commissions`) |
| **Batch 5** | `admin-audit-logs` | Admin | Audit Logs Viewer (`/admin/audit-logs`) |
| **Batch 5** | `shared-reports-exports` | Shared (Admin / Organizer) | System Reports & Exports (`/admin/reports` all 8 SRS reports; `/organizer/reports` #2–#8) |

---

## 12. Design Consistency Rules for Future Stitch Screens

Every screen generated in Google Stitch for DAFTECH **must** obey the following invariants:

1. **Shared Token Adherence:** Use only the Section B color palette and Section C typography scale; never introduce arbitrary brand hues, gradients, or unapproved fonts.
2. **Unified Component Anatomy:** All primary/secondary/danger buttons, form inputs, validation messages, cards, tables, pagination bars, and modals must share identical padding, border radius (`rounded-lg` for controls, `rounded-xl` for cards/containers, `rounded-full` for badges), and focus rings.
3. **Portal Navigation Integrity:** Every screen must sit inside its designated portal shell (Auth minimal card, Public/Customer top bar, Organizer `260px` sidebar with approval-gate awareness, Admin `260px` sidebar with role chip) and never expose navigation links belonging to another role.
4. **Strict Status Badge Fidelity:** Status pills must use the exact Phase 1 v4.0 enum names (or faithful title-case mappings of them) and the exact Section B.4 color tokens—never inventing statuses like `PUBLISHED`, `REFUND_PENDING`, or `EVENT_CANCELLED`.
5. **Consistent Localization & Numerical Alignment:** Monetary amounts must always display `ETB` (`ETB X,XXX.XX`), numerical/monetary table columns must be right-aligned with `tabular-nums`, and system IDs (`ticket_number`, `order_number`, `payment_reference`, `request_id`) must use `font-mono`.
6. **Mandatory Tri-State Completeness:** Every data-driven screen specification must account for **Loading** (`app-loading-state`), **Error with Retry & Request ID** (`app-error-state`), and **Empty with Action Slot** (`app-empty-state`).
7. **Responsive Parity:** Organizer and Admin tables/forms must remain usable down to tablet/mobile (`< 1024px`) via collapsible drawers and responsive scroll/stacking, while Public/Customer and Entrance Check-In screens must prioritize single-column mobile ergonomics (`>= 44px` touch targets).
8. **Zero Invented Business Rules:** Never depict guest checkout (`customer_id NOT NULL`), interactive seat-map selection, automated bank payouts, automated SkyPay refunds, or unapproved organizers creating events.

### 12.1 Stitch Sample Data Convention
All Stitch screens must use realistic Ethiopian / Addis Ababa domain data matching Phase 1 v4.0 formats—**never USD (`$`)**:
- **Venues & Locations:** *Millennium Hall (Addis Ababa)*, *Ethiopian Skylight Hotel*, *Addis Ababa Exhibition Center*, *Ghion Hotel Grounds*, *Science Museum Hall*.
- **Currency & Pricing:** Always `ETB` (`ETB 1,500.00`, `ETB 3,000.00`, `ETB 500.00`, `ETB 45,000.00`), never `$`.
- **Spec-Accurate Identifiers (`font-mono`):** Orders `ORD-2026-00412`, Payments `PAY-2026-9F2A`, Tickets `TKT-8F3A-92C1`, Request IDs `req-7c1e9b0a`.
- **Sample Organizations & Actors:** *Abebe Events PLC*, *Selamawit Tadesse* (Customer), *Dawit Mekonnen* (Organizer), *Zerabruk Assefa* (Admin), emails `@daftech-events.et` / `@example.et`.
