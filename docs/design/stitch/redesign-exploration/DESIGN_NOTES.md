# Crowdline UI Redesign Exploration — Design Notes

**Scope:** Design exploration only (zero Angular, TypeScript, HTML, CSS, routing, or backend changes).  
**Primary Inspiration Reference:** [`Styleguides AI inspiration_ Make your kit feel “shippable”.png`](../../inspirations/Styleguides%20AI%20inspiration_%20Make%20your%20kit%20feel%20%E2%80%9Cshippable%E2%80%9D.png)  
**Stitch Project Resource:** `projects/17857866233586182439` (`Crowdline UI Redesign Exploration`)  
**Stitch Design System Asset:** `assets/1433346420537539625` (`Crowdline Architectural Slate & Coral Design System`)  
**Workspace URL:** `https://stitch.withgoogle.com` (Project ID: `17857866233586182439`)

---

## 1. Inspiration Analysis & Extracted Visual Direction

Inspection of [`Styleguides AI inspiration_ Make your kit feel “shippable”.png`](../../inspirations/Styleguides%20AI%20inspiration_%20Make%20your%20kit%20feel%20%E2%80%9Cshippable%E2%80%9D.png) revealed a disciplined **"System OS" tactile architectural UI kit** characterized by:

1. **Overall Visual Identity:** Matte deep slate-teal surfaces paired with a warm sunlit coral-peach primary accent, crisp hairline borders, and precision technical metadata.
2. **Layout & Framing:** Component groups are framed inside thin `1px` architectural borders with clear uppercase section eyebrows and structured horizontal dividers—creating visual calm and clear scannability without floating shadow bloat.
3. **Typography & Hierarchy:**
   - **Headlines:** Geometric sans-serif (`Plus Jakarta Sans`, `700`/`600`, tight `-0.02em` tracking).
   - **Body & Tables:** Neutral high-legibility sans-serif (`Inter`, `13px–14px`).
   - **Technical Labels & Financial Data:** Monospace (`JetBrains Mono` with `tabular-nums`) for uppercase micro-labels, ETB currency values, ticket counts, dates, and pagination numbers.
4. **Color Palette:**
   - **Canvas Background:** `#121C1E` (deep slate-teal)
   - **Card / Sidebar / Header Surface:** `#182528`
   - **Elevated Inputs / Table Header / Segmented Track:** `#1F3034`
   - **Hairline Borders:** `#2D4347` (subtle) and `#3E5A60` (interactive)
   - **Primary Accent:** `#FF9A85` (warm coral-peach) with `#121C1E` dark ink text on solid fills for high contrast
   - **Semantic Accents:** Mint-sage `#6EE7B7` (approved / available / commission), Amber `#FCD34D` (pending / low stock / sales closed), Rose `#FB7185` (suspended / sold out / failed), Sky `#7DD3FC` (review counts / info)
5. **Component Discipline & Radii:**
   - Crisp `6px–8px` radii (`ROUND_EIGHT` on panels/cards, `6px` on buttons/inputs, `4px` on pagination squares, `9999px` on compact status pills).
   - Segmented control tracks (`Last 7 Days` | `Last 30 Days` | `This Month` | `All Time`), filter chips, structured table headers (`#1F3034`), and compact square pagination (`Previous` `[1]` `2` `3` `Next`).
6. **Intentional Restraint (Adapted for Production):**
   - Poster-level radial ambient glows and neon icon blooms present in the reference artwork were intentionally **omitted** so Crowdline's operational tables, charts, and event photography remain crisp, readable, and production-grade.

---

## 2. Screen 1: Admin Dashboard Redesign

- **Stitch Screen ID:** `86e18d0a18ef47eba9294062c5f95be0` (`projects/17857866233586182439/screens/86e18d0a18ef47eba9294062c5f95be0`)
- **Exported Artifacts:**
  - Screenshot: [`admin-dashboard-redesign.png`](./admin-dashboard/admin-dashboard-redesign.png)
  - HTML/Tailwind Export: [`admin-dashboard-redesign.html`](./admin-dashboard/admin-dashboard-redesign.html)
- **Functional Parity with Angular (`admin-dashboard.ts` / `admin-dashboard.html` / `app.html`):**
  - **Shell & Navigation:** Preserves the `260px` sidebar with `DT` + `Crowdline` + `ADMIN` chip, all 9 admin navigation destinations (`Dashboard`, `Users`, `Organizers`, `Events`, `Transactions & Refunds`, `Commission Rules`, `Reports`, `Audit Logs`, `Notifications`), `64px` top bar with breadcrumb, notification bell + unread badge, and user profile menu (`Account Profile & Password`, `Sign Out`).
  - **Page Actions & Date Filter:** Preserves `System Reports` (`/admin/reports`) and `Commission Rules` (`/admin/commissions`) header CTAs, plus `From` / `To` date inputs, `Apply` / `Reset`, and all 4 quick presets (`Last 7 Days`, `Last 30 Days`, `This Month`, `All Time`).
  - **KPI Grid & Operational Queues:** Preserves all 4 `AdminDashboardResponse` KPI cards (`Organizers`, `Events Status`, `Customers & Tickets Sold`, `Gross Transaction Volume` with commission & net liability breakdown) and all 4 operational queue links (`Pending Organizers`, `Pending Events`, `Refund Required Orders`, `SkyPay Attention Queue`).
  - **Analytics Chart:** Uses a dual-series **line chart** matching `chartType="line"` in `admin-dashboard.html` (`Gross Volume (ETB)` vs. `Platform Commission (ETB)`) alongside the `Successful · Failed Payments` counter.
  - **Summary Tables:** Stacks `Top Organizer Performance Summary` (5 columns) and `Top Event Performance Summary` (6 columns) full-width so every column renders cleanly without the horizontal clipping present in the earlier baseline design.
- **Notes & Minor Caveats Observed in the Exported Render:**
  - An interactive `edit_screens` pass (session `16050212032505635564`) refined three micro-layout details in Stitch's session state (tighter KPI card vertical spacing, single-line `ETB 24,680,000` sizing, single-line `SkyPay Attention Queue` pills, and `checked_in / sold` ratio display in the `ATTENDANCE` column). However, the downloaded screen snapshot (`files/b63fcd3f97ca4228affea3193d7c9f21` and `files/67b8ae0dfa1140599bbb808ec7a8fb89`) reflects the initial generated artifact where `ATTENDANCE` displays percentages (`93.3%`, `92.5%`, `37.3%`) rather than the `checked_in_quantity / sold_quantity` ratio (`admin-dashboard.html` L263), and Card 4 wraps `ETB` above `24,680,000`. If implemented, those minor spacing/ratio adjustments should be applied per the Angular template.

---

## 3. Screen 2: Public Home Page Redesign

- **Stitch Screen ID:** `86048ee5f87b48f68c9a6eaffae29ad3` (`projects/17857866233586182439/screens/86048ee5f87b48f68c9a6eaffae29ad3`)
- **Exported Artifacts:**
  - Screenshot: [`public-home-redesign.png`](./public-home/public-home-redesign.png)
  - HTML/Tailwind Export: [`public-home-redesign.html`](./public-home/public-home-redesign.html)
- **Functional Parity with Angular (`events-landing.ts` / `app.html`):**
  - **Top Navigation Bar (`64px`):** Preserves `DT` + `Crowdline`, `Browse Events` (`/events`), `Sign In` (`/auth/login`), and `Create Account` (`/auth/register`). (Authenticated customer `My Orders`, `My Tickets`, notification bell, and profile menu remain part of the shared `app.html` shell.)
  - **Discovery Header & Filter Toolbar (`FR-07`):** Preserves the `Crowdline Event Discovery` eyebrow, `Upcoming Events in Ethiopia` heading, live `18 events available` counter, and all 5 filter controls (`Search Events` `q`, `Category` `category`, `Location` `location`, `From Date` `date_from`, `To Date` `date_to`, `Search` submit, and `Reset All Filters`).
  - **Quick-Select Category Chips:** Adds quick-filter chips directly bound to the 6 existing `EVENT_CATEGORIES` (`All Categories`, `Concert`, `Festival`, `Exhibition`, `Sports`, `Conference`, `Other`) inspired by the reference kit's chip pattern without inventing new backend parameters.
  - **3-Column Event Card Grid:** Preserves all `PublicEventSummary` fields: 16:9 cover image, category badge, `Sales Closed` indicator when `!is_purchasable`, `start_date`, `name`, `location`, `Hosted by {{ event.organizer?.organization_name }}` (restoring an Angular field missing from the earlier Stitch baseline), `starting_price` (`From ETB ...`), availability badge (`available` / `left` / `Sold Out`), and `View Details ->` link to `/events/:id`.
  - **Pagination Footer:** Preserves `Showing X–Y of Z events` alongside compact square page navigation (`Previous`, `[1]`, `2`, `3`, `Next`).
