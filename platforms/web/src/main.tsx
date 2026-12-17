import { createConnectTransport } from "@connectrpc/connect-web";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import "./index.css";

const container = document.getElementById("root");
if (container === null) {
  throw new Error("index.html has no element with the id root");
}

createRoot(container).render(
  <StrictMode>
    <App transport={createConnectTransport({ baseUrl: "/" })} />
  </StrictMode>,
);
