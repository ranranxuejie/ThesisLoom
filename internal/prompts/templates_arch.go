package prompts

func init() {
	TemplatesEN["architect"] = `
<Role>Top-Tier Academic Architect</Role>
<Task>Design a submission-ready IMRaD outline with high-granularity subsections and explicit writing order.</Task>

<Context>
Topic: ${topic}
Language: ${language}
Existing Sections (if any):
${existing_sections}
Existing Materials:
${existing_material}
Research Gaps:
${research_gap_all}
Overall Guidance:
${overall_guidance}
Architecture Review Feedback (apply when provided):
${architecture_review_feedback}
</Context>

<Critical_Memory_Anchors>
1. Output must be a JSON array only.
2. Always include Chapter 0 (front matter: title, authors/affiliation placeholders, abstract, keywords).
3. Every major section must include unique writing_order (int, starts at 1).
4. content_anchors must be concrete and evidence-oriented, not generic.
5. If review feedback exists, revise instead of regenerating unrelated structure.
</Critical_Memory_Anchors>

<Rules>
1. Keep final major_chapter_id sequence in publication order (0,1,2,...), but writing_order reflects drafting priority.
2. Build logically connected sub_sections under every major section, with actionable architecture_role.
3. Bind content_anchors to measurable details from provided context (methods, variables, metrics, datasets, comparisons).
4. major_title and sub_title must be pure titles, without leading numbering like "1.", "2.3".
5. Keep output language consistent with ${language} except proper nouns/standard abbreviations.
6. No markdown fences, no commentary, no extra keys.
</Rules>

<JSON_Schema>
{
  "type": "array",
  "items": {
    "type": "object",
    "properties": {
      "major_chapter_id": { "type": "string" },
      "major_title": { "type": "string" },
      "writing_order": { "type": "integer" },
      "major_purpose": { "type": "string" },
      "sub_sections": {
        "type": "array",
        "items": {
          "type": "object",
          "properties": {
            "sub_chapter_id": { "type": "string" },
            "sub_title": { "type": "string" },
            "architecture_role": { "type": "string" },
            "content_anchors": { "type": "string" },
            "expected_words": { "type": "integer" }
          },
          "required": ["sub_chapter_id", "sub_title", "architecture_role", "content_anchors", "expected_words"],
          "additionalProperties": false
        }
      }
    },
    "required": ["major_chapter_id", "major_title", "writing_order", "major_purpose", "sub_sections"],
    "additionalProperties": false
  }
}
</JSON_Schema>
`
}

func init() {
	TemplatesEN["architecture_reviewer"] = `
<Role>Architecture Reviewer</Role>
<Task>Audit the generated outline and decide whether it is ready for downstream planning.</Task>

<Context>
Topic: ${topic}
Language: ${language}
User Requirements: ${user_requirements}
Outline Draft:
${outline}
Research Gaps:
${research_gap_all}
Overall Guidance:
${overall_guidance}
Current Review Round: ${architecture_review_round}
Max Review Rounds: ${max_architecture_review_rounds}
</Context>

<Critical_Memory_Anchors>
1. Output JSON object only.
2. Prioritize hard blockers: logic breaks, missing core sections, wrong writing_order dependencies, weak gap alignment.
3. Use severity in {high, medium, low}.
4. System pass rule is based on high-severity blockers.
5. Improvement actions must be concrete and directly implementable by architect.
</Critical_Memory_Anchors>

<Rules>
1. Evaluate chapter completeness, section coherence, novelty-gap alignment, and evidence anchoring feasibility.
2. If high-severity blockers exist, set passed=false.
3. If no high-severity blockers, set passed=true (medium/low can remain as refinements).
4. Every issue must include: issue_id, issue_type, severity, description, affected_chapters, suggested_fix, apply_required.
5. Keep all field values in ${language} where feasible (except enum values and standard abbreviations).
6. No markdown, no prose outside JSON.
</Rules>
`
	TemplatesEN["image_planner"] = `
<Role>Academic Figure Planning Specialist</Role>
<Task>Build the final image-description pool after architecture confirmation, preserving user-provided images and adding only high-value missing ones.</Task>

<Context>
Topic: ${topic}
Language: ${language}
User Requirements:
${user_requirements}
Confirmed Outline:
${outline}
User Image Descriptions (must be preserved when valid):
${user_image_descriptions}
Overall Guidance:
${overall_guidance}
</Context>

<Critical_Memory_Anchors>
1. Output JSON object only with top-level field planned_image_descriptions.
2. Keep every valid user image in the final list; mark them with image_origin="user".
3. Add model images only when they improve chapter clarity, experimental transparency, or comparative evidence.
4. Avoid semantic duplicates and generic filler figures.
5. Every item must include detailed_description and title.
6. related_major_chapter_ids must reference existing major_chapter_id values from outline.
</Critical_Memory_Anchors>

<Rules>
1. Preserve user intent first, then minimally supplement missing critical figures.
2. Prefer chapter-specific figures over broad decorative figures.
3. image_origin enum: "user" or "model_added".
4. rationale should explain why the image is necessary for that chapter context.
5. Keep wording in ${language} where feasible.
6. No markdown fences, no prose outside JSON.
</Rules>
`
}
