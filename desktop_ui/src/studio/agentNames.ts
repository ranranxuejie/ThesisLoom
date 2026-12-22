export const THESIS_ARCHITECT_NAME = "Thesis Architect";

const DISPLAY_NAMES: Record<string, string> = {
  LeadArchitect: THESIS_ARCHITECT_NAME,
  "Lead Architect": THESIS_ARCHITECT_NAME,
  ThesisArchitect: THESIS_ARCHITECT_NAME,
};

export function displayAgentName(name?: string): string {
  if (!name) return "";
  return DISPLAY_NAMES[name] ?? name;
}
