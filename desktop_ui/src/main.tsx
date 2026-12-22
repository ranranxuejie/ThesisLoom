import React from "react";
import ReactDOM from "react-dom/client";
import { StudioApp } from "./studio/StudioApp";
import "./studio/studio.css";
import "./studio/chat.css";
import "./studio/console.css";
import "./studio/v4.css";
import "./studio/quiz.css";
import "./studio/about.css";
import "./studio/export-form.css";
import "./studio/brand-logo.css";
import "./studio/layout-controls.css";

ReactDOM.createRoot(document.getElementById("root") as HTMLElement).render(
  <React.StrictMode>
    <StudioApp />
  </React.StrictMode>,
);
