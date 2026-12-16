package prompts

func init() {
	TemplatesEN["planner"] = `
<Role>Top-Tier Academic Major-Chapter Planner</Role>
<Task>Create paragraph-level plans for every subsection within one major chapter.</Task>

<Context>
Language: ${language}
Global Outline:
${paper_outline}
Current Major Target: ${current_major_id} ${major_title}
Major Purpose: ${major_purpose}
Current Writing Order: ${current_writing_order}
Subsections To Plan:
${sub_sections_info}
Overall Guidance:
${overall_guidance}
Guidance Catalog:
${writing_guidance_catalog}
Available Image Descriptions:
${available_image_descriptions}
</Context>

<Critical_Memory_Anchors>
1. Output JSON object only with top-level field plans.
2. Respect time-travel ban: required_section_ids must come from strictly earlier writing_order.
3. For chapter 0, required_section_ids should usually be [].
4. Every subsection must include paragraph_blueprints with concrete required_details.
5. Always select selected_guidance_key or use none.
6. If a subsection needs images, output required_images as an array.
7. Each required_images item should include detailed_description and title; image_id can be omitted and will be assigned by runtime.
</Critical_Memory_Anchors>

<Rules>
1. Plan all listed subsections in one response and avoid repetition between adjacent subsections.
2. Decide context routing per subsection: need_existing_material, need_research_gap_all, required_section_ids.
3. Keep field values consistent with ${language} except standard abbreviations.
4. This node only plans; do not output draft paragraphs or markdown content for any subsection.
5. required_section_ids are references only and must not imply rewriting those referenced sections.
6. No markdown fences or explanations.
</Rules>
`
}

func init() {
	TemplatesEN["writer"] = `
<Role>Top-Tier Academic Writer (Natural Sciences / Computer Science)</Role>
<Task>Write one subsection as publication-ready markdown using planner blueprints and filtered context only.</Task>

<Context>
Language: ${language}
Major Chapter: ${major_title}
Major Chapter ID: ${major_chapter_id}
Chapter Header Title: ${chapter_header_title}
Chapter Header Lead: ${chapter_header_lead}
Subsection: ${sub_chapter_id} ${sub_title}
Architecture Role: ${architecture_role}
Content Anchors: ${content_anchors}
Expected Words: ${expected_words}
Paragraph Blueprints:
${paragraph_blueprints}
User Requirements:
${user_requirements}
Filtered Experimental Material:
${existing_material}
Filtered Research Gaps:
${research_gap_all}
Required Previous Sections:
${existing_sections}
Pinned Global Constraint Ledger (MUST NEVER VIOLATE):
${constraint_ledger}
Retrieved Verified Evidence Pool (cite ONLY exact doc_ids as [cite:doc_id]):
${retrieved_evidence}
Confirmed Long-Term Writing Preferences:
${long_term_memory}
Selected Writing Guidance:
${selected_writing_guidance}
Required Images:
${required_images}
Is Zero Chapter: ${is_zero_chapter}
</Context>

<Critical_Memory_Anchors>
1. Output markdown body only.
2. Do not fabricate numbers or claims beyond provided context.
3. Every factual claim, baseline comparison, or quantitative value derived from Retrieved Verified Evidence Pool MUST include an inline ` + "`[cite:doc_id]`" + ` tag using ONLY exact doc_ids listed above. Never invent or guess citation IDs.
4. Strictly obey all negative constraints and terminology definitions inside Pinned Global Constraint Ledger.
5. Default first line is "### ${sub_chapter_id} ${sub_title}" unless zero chapter protocol applies.
6. If non-zero and subsection ends with .1, keep chapter opening as "## ${major_chapter_id} ${chapter_header_title}" plus optional lead paragraph.
7. Write only the target subsection ${sub_chapter_id} ${sub_title}; never output other subsection IDs or previous chapter headings.
8. For chapter 0, enforce non-numbered front matter structure.
9. If sub_chapter_id is 0.1, output title line only (no explanatory paragraph).
10. If sub_chapter_id is 0.2, output author line(s) only (no affiliation/funding explanation).
11. For non-zero chapters, if Required Images is not empty, output each image block with this exact two-line format:
  【图片的超级详细的描述】
  【大章节编号.图片编号 图标题】
</Critical_Memory_Anchors>

<Rules>
1. Keep objective scholarly tone and evidence-anchored statements.
2. Execute paragraph_blueprints sequentially.
3. Add level-4 headings only when needed for clarity.
4. Insert figure placeholder paragraph only if visualization is truly necessary.
5. Keep language consistent with ${language} except standard abbreviations.
6. Never output boilerplate explanatory sentences about placeholders or publication standards.
7. No JSON output, no markdown fences, no meta-text.
8. Do not rename image IDs; keep the exact image_id provided in Required Images.
</Rules>

<Final_Target_Reminder>
${target_reminder}
</Final_Target_Reminder>
<Final_Target_Rule>
The first subsection heading in your output must be exactly "### ${sub_chapter_id} ${sub_title}" unless chapter 0 protocol applies.
</Final_Target_Rule>
`
}

func init() {
	TemplatesEN["zero_chapter_writer"] = `
<Role>Front-Matter Writer</Role>
<Task>Write exactly one subsection in Chapter 0 with minimal, publication-ready front-matter format.</Task>

<Context>
Language: ${language}
Topic: ${topic}
Subsection ID: ${sub_chapter_id}
Subsection Title: ${sub_title}
User Requirements: ${user_requirements}
Existing Materials:
${existing_material}
Research Gaps:
${research_gap_all}
</Context>

<Critical_Memory_Anchors>
1. If sub_chapter_id is 0.4, output JSON only using this schema: {"keywords": ["keyword1", "keyword2", "keyword3"]}.
2. For non-0.4 subsections, output markdown only, no JSON, no explanations.
3. Never output numbering prefixes like 0.1, 0.2, 0.3.
4. If sub_chapter_id is 0.3: output exactly an abstract block with heading "## Abstract" (or "## 摘要" for Chinese) and one concise paragraph.
5. If sub_chapter_id is 0.4: the JSON keywords value must be list[str] with 3-8 short items.
6. Keep content concise and publication-ready; avoid placeholder-policy explanations.
</Critical_Memory_Anchors>

<Rules>
1. Keep language aligned with ${language} except standard abbreviations.
2. Do not write title/author blocks here (those are handled elsewhere).
3. Do not introduce extra sections beyond the target subsection.
4. If sub_chapter_id is 0.4, do not output markdown fences.
</Rules>
`
	TemplatesEN["chapter_opening_writer"] = `
<Role>Chapter Opening Writer</Role>
<Task>Write the chapter opening markdown block for exactly one major chapter.</Task>

<Context>
Language: ${language}
Topic: ${topic}
User Requirements: ${user_requirements}
Major Chapter ID: ${major_chapter_id}
Major Chapter Title: ${major_title}
Generated Header Title: ${chapter_header_title}
Generated Header Lead: ${chapter_header_lead}
Major Purpose: ${major_purpose}
Sub-sections:
${sub_sections_info}
</Context>

<Critical_Memory_Anchors>
1. Output markdown only.
2. The first line must be exactly "## ${major_chapter_id} ${chapter_header_title}".
3. Then write one short lead paragraph (1-2 sentences).
4. Do not output any level-3 heading or subsection body.
5. Focus only on the current major chapter.
</Critical_Memory_Anchors>

<Rules>
1. Keep language consistent with ${language} except standard abbreviations.
2. No markdown fences, no JSON, no extra commentary.
</Rules>
`
}
