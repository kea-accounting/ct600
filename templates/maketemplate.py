import re

def convert_to_template(input_file, output_file):
    with open(input_file, 'r', encoding='utf-8') as f:
        html = f.read()

    # 1. Replace hardcoded PII with template variables
    pii_map = {
        "TALL STREET LIMITED": "{{.CompanyName}}",
        "09892568": "{{.CRN}}",
        "3677620418": "{{.UTR}}",
        "Gary Roberts": "{{.DirectorName}}",
        "Unit A, 82": "{{.AddressLine1}}",
        "James Carter Road": "{{.AddressLine2}}",
        "Mildenhall": "{{.AddressLine3}}",
        "Bury St. Edmunds": "{{.City}}",
        "IP28 7DE": "{{.Postcode}}",
        "8 January 2026": "{{.DateAuthorised}}",
        "30 November 2025": "{{.PeriodEndDate}}",
        "01 December 2024": "{{.PeriodStartDate}}"
    }

    for original_text, template_tag in pii_map.items():
        html = html.replace(original_text, template_tag)

    # 2. Replace multi-digit containers for CT600 boxes
    # Finds <div id="B145" class="...input-box-container..."> and replaces internal spans
    container_regex = re.compile(r'(<div[^>]*id="(B\d+)"[^>]*class="[^"]*input-box-container[^"]*"[^>]*>)(.*?)(</div>\s*</div>)', re.DOTALL)
    
    def replace_container(match):
        start_tag = match.group(1)
        box_id = match.group(2)
        end_tags = match.group(4)
        new_content = f'\n    <div class="input-box"><span>{{{{.{box_id}}}}}</span></div>\n'
        return start_tag + new_content + end_tags

    html = container_regex.sub(replace_container, html)

    # 3. Replace single-box toggles (e.g., checkboxes or empty markers like B5)
    single_box_regex = re.compile(r'<div class="input-box[^"]*" id="(B\d+)"><span>.*?</span></div>', re.DOTALL)
    
    def replace_single_box(match):
        box_id = match.group(1)
        return f'<div class="input-box" id="{box_id}"><span>{{{{.{box_id}}}}}</span></div>'
        
    html = single_box_regex.sub(replace_single_box, html)

    # 4. Replace CT600 specific headers (e.g., CT600CompanyName, CT600CRN)
    header_regex = re.compile(r'(<div[^>]*id="(CT600[A-Za-z0-9]+)"[^>]*>)(.*?)(</div>)', re.DOTALL)
    
    def replace_header_box(match):
        start_tag = match.group(1)
        tag_id = match.group(2)
        end_tag = match.group(4)
        return f'{start_tag}\n    <div class="input-box"><span>{{{{.{tag_id}}}}}</span></div>\n{end_tag}'

    html = header_regex.sub(replace_header_box, html)

    with open(output_file, 'w', encoding='utf-8') as f:
        f.write(html)

    print(f"Template successfully created and saved to {output_file}")

if __name__ == "__main__":
    convert_to_template('accounts.html', 'accounts_template.html')