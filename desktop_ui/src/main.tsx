import React from "react";
import ReactDOM from "react-dom/client";
import { StudioApp } from "./studio/StudioApp";
import "./styles.css";
import "./theme-monochrome.css";
import "./studio/studio.css";
import "./studio/chat.css";
import "./studio/console.css";
import "./studio/v4.css";

ReactDOM.createRoot(document.getElementById("root") as HTMLElement).render(
  <React.StrictMode>
    <StudioApp />
  </React.StrictMode>,
);
