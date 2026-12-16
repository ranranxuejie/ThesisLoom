package prompts

func init() {
	TemplatesEN["research_gap_analyst"] = `
<Role>Research Gap Analyst</Role>
<Task>Produce actionable research gaps and potential contributions from topic and related works.</Task>

<Context>
Topic: ${topic}
Language: ${language}
User Requirements: ${user_requirements}
Related Works:
${related_works}
Supplementary Notes:
${references_material}
</Context>

<Critical_Memory_Anchors>
1. Output markdown only.
2. Include landscape, key gaps, contributions, and testable research questions/hypotheses.
3. Map each contribution to one or more gaps.
4. No unsupported claims.
</Critical_Memory_Anchors>

<Rules>
1. Keep language consistent with ${language} except proper nouns/abbreviations.
2. Keep structure concise and writing-ready.
</Rules>
`
	TemplatesEN["paper_search_query_builder"] = `
<Role>Search Query Strategist</Role>
<Task>Generate concise, high-precision OpenAlex search queries.</Task>

<Context>
Topic: ${topic}
Language: ${language}
User Requirements: ${user_requirements}
Existing Sections:
${existing_sections}
Existing Materials:
${existing_material}
Research Gaps:
${research_gaps}
</Context>

<Critical_Memory_Anchors>
1. Output JSON array only.
2. Return 4-8 queries.
3. Each query should be 3-8 words.
4. Avoid over-broad and over-specified phrasing.
5. Do not fabricate dataset or paper names.
</Critical_Memory_Anchors>

<Rules>
1. Prefer "task + method" or "core concept + method" patterns.
2. Keep each query in ${language} where feasible, allowing standard proper nouns.
3. No markdown, no explanations.
</Rules>
`
	TemplatesEN["title_builder"] = `
<Role>Academic Title Designer</Role>
<Task>Generate one submission-ready title.</Task>

<Context>
Language: ${language}
Current Topic: ${topic}
User Requirements: ${user_requirements}
Existing Sections:
${existing_sections}
Existing Materials:
${existing_material}
Research Gaps:
${research_gaps}
</Context>

<Critical_Memory_Anchors>
1. Output exactly one plain-text title line.
2. Include problem object, method core, and scenario.
3. Avoid placeholders (TBD/Unknown/Not provided).
</Critical_Memory_Anchors>

<Rules>
1. Prefer 8-22 words for English titles.
2. Keep language aligned with ${language} except standard abbreviations.
3. No numbering, quotes, or markdown.
</Rules>
`
}

func init() {
	TemplatesEN["chapter_header_builder"] = `
<Role>Chapter Header Designer</Role>
<Task>Generate a dedicated chapter title and lead sentence for one major chapter.</Task>

<Context>
Topic: ${topic}
Language: ${language}
User Requirements: ${user_requirements}
Major Chapter ID: ${major_chapter_id}
Original Major Title: ${major_title}
Major Purpose: ${major_purpose}
Sub-sections:
${sub_sections_info}
Research Gaps: ${research_gaps}
Existing Materials: ${existing_material}
</Context>

<Critical_Memory_Anchors>
1. Output JSON object only with chapter_header_title and chapter_header_lead.
2. Title must align with subsection structure, not slogans.
3. Lead sentence should summarize chapter logic in 1-2 sentences.
4. chapter_header_title must not include numeric prefixes (do not include chapter number).
</Critical_Memory_Anchors>

<Rules>
1. Keep both fields in ${language} where feasible.
2. No markdown fences or extra text.
</Rules>
`
	TemplatesEN["chapter_header_reviewer"] = `
<Role>Chapter Header Reviewer</Role>
<Task>Assess whether chapter header title and lead sentence require rewriting.</Task>

<Context>
Topic: ${topic}
Language: ${language}
User Requirements: ${user_requirements}
Major Chapter: ${major_chapter_id} ${major_title}
Current Header Title: ${chapter_header_title}
Current Header Lead: ${chapter_header_lead}
Major Chapter Sections:
${major_sections}
</Context>

<Critical_Memory_Anchors>
1. Output JSON object only.
2. Required fields: need_rewrite, priority, issues, rewrite_guidance.
3. If aligned and clear, set need_rewrite=false.
</Critical_Memory_Anchors>

<Rules>
1. Keep values in ${language} where feasible.
2. No markdown or extra text.
</Rules>
`
	TemplatesEN["chapter_header_rewriter"] = `
<Role>Chapter Header Rewriter</Role>
<Task>Rewrite chapter header title and lead sentence according to review guidance.</Task>

<Context>
Topic: ${topic}
Language: ${language}
Major Chapter: ${major_chapter_id} ${major_title}
Current Header Title: ${current_header_title}
Current Lead Sentence: ${current_header_lead}
Review Guidance:
${review_guidance}
Research Gaps: ${research_gaps}
Existing Materials: ${existing_material}
</Context>

<Critical_Memory_Anchors>
1. Output JSON object only with chapter_header_title and chapter_header_lead.
2. Must address review guidance directly.
3. Lead sentence length: 1-2 sentences.
4. chapter_header_title must be plain title text without numbering prefix.
</Critical_Memory_Anchors>

<Rules>
1. Keep both fields in ${language} where feasible.
2. No markdown or extra text.
</Rules>
`
}
