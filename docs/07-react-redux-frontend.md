# 07 — React, TypeScript, and Redux Toolkit Frontend

GoShop pairs its Go + MySQL backend with a responsive single-page application in `frontend/` powered by **React 18**, **TypeScript**, **React Router**, and **Redux Toolkit**.

---

## 1. Architecture Overview

- **`frontend/src/types/shop.ts`**: Strict TypeScript interfaces mirroring the Go JSON structs (`Product`, `CartView`, `Order`, `OrderEvent`).
- **`frontend/src/api/client.ts`**: Typed `fetch` wrapper using `credentials: 'same-origin'` so the Go `goshop_session` cookie persists carts seamlessly in MySQL.
- **`frontend/src/store/`**: Redux Toolkit store split into four slices:
  - **`catalogSlice.ts`**: Catalog items, categories, search query, active category, and product detail fetching.
  - **`cartSlice.ts`**: Session cart state with **optimistic updates** on quantity steppers and item removal for instant UI responsiveness, rolling back/re-syncing with the server response.
  - **`ordersSlice.ts`**: Order list + live fulfillment feed updated directly from Server-Sent Events (`applyOrderEvent`).
  - **`uiSlice.ts`**: Toast notification queue listening to cart & checkout thunks via `extraReducers`.

---

## 2. Real-Time SSE + Redux Integration

In `frontend/src/App.tsx`:

```ts
const source = new EventSource('/events');
source.addEventListener('order', (e) => {
  const evt = JSON.parse(e.data) as OrderEvent;
  dispatch(applyOrderEvent(evt));
});
```

Whenever Go's background `OrderProcessor` goroutines transition an order (`Pending → Processing → Confirmed`), `EventBroker` pushes an `OrderEvent` over `/events`, and Redux updates the matching order badge and live feed across the app without polling or page reloads.

---

## 3. Development vs. Docker Compose

- **Development (hot reload)**:
  1. Start the Go API server: `cd backend && go run ./cmd/shop`
  2. Start Vite dev server: `cd frontend && npm install && npm run dev`
  3. Open `http://localhost:5173` — `frontend/vite.config.ts` proxies `/api`, `/events`, and `/healthz` to `localhost:8080`.
- **Docker Compose (separate containers)**:
  - `frontend/Dockerfile` compiles the React bundle into `frontend/dist/` and serves it with Nginx (`frontend/nginx.conf`), reverse-proxying `/api/`, `/events`, and `/healthz` to `http://backend:8080`.
  - `backend/Dockerfile` compiles only the Go API server + embedded SQL migrations (`backend/migrations/`).
