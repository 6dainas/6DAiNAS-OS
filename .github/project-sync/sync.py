#!/usr/bin/env python3
"""Fill GitHub Project fields for the audit issues.

For every issue in this repository carrying the audit label, make sure it is
on the project board and set:

  Priority     from the P0-critical / P1-high / P2-medium / P3-low label
  Size         from the "**Effort:** S|M|L" line in the issue body
  Estimate     days for that effort (config.json: estimate_days)
  Start date   closed: the day the issue was opened; open: schedule by priority
  Target date  closed: the day it was closed;        open: schedule by priority
  Status       "Done" for closed issues; open issues follow a status:* label
               (status:ready / status:in-progress / status:in-review)

Only values that differ from the board are written. Fields that don't exist
on the board are skipped with a notice.

Environment: GH_TOKEN (a token with `project` and `repo` scopes),
GITHUB_REPOSITORY (owner/name). Pass --dry-run to only print the plan.
"""
import json
import os
import re
import sys
import time
import urllib.request

API = "https://api.github.com/graphql"
HERE = os.path.dirname(os.path.abspath(__file__))
PRIORITY_LABEL = re.compile(r"^(P[0-3])-")
EFFORT = re.compile(r"\*\*Effort:\*\*\s*([SML])\b")


def gql(token, query, variables):
    req = urllib.request.Request(
        API,
        data=json.dumps({"query": query, "variables": variables}).encode(),
        headers={"Authorization": f"Bearer {token}", "Content-Type": "application/json"},
    )
    with urllib.request.urlopen(req, timeout=60) as resp:
        data = json.load(resp)
    if data.get("errors"):
        raise RuntimeError(json.dumps(data["errors"], indent=2))
    return data["data"]


PROJECT_Q = """
query($login: String!, $number: Int!) {
  %s(login: $login) {
    projectV2(number: $number) {
      id title
      fields(first: 50) {
        nodes {
          ... on ProjectV2FieldCommon { id name dataType }
          ... on ProjectV2SingleSelectField { options { id name } }
        }
      }
    }
  }
}"""

ISSUES_Q = """
query($owner: String!, $name: String!, $label: String!, $after: String) {
  repository(owner: $owner, name: $name) {
    issues(first: 50, after: $after, labels: [$label], states: [OPEN, CLOSED]) {
      pageInfo { hasNextPage endCursor }
      nodes {
        id number state createdAt closedAt body
        labels(first: 20) { nodes { name } }
        projectItems(first: 20) {
          nodes {
            id
            project { id }
            fieldValues(first: 30) {
              nodes {
                ... on ProjectV2ItemFieldSingleSelectValue { optionId field { ... on ProjectV2FieldCommon { id } } }
                ... on ProjectV2ItemFieldNumberValue { number field { ... on ProjectV2FieldCommon { id } } }
                ... on ProjectV2ItemFieldDateValue { date field { ... on ProjectV2FieldCommon { id } } }
              }
            }
          }
        }
      }
    }
  }
}"""

ADD_ITEM = """
mutation($project: ID!, $content: ID!) {
  addProjectV2ItemById(input: {projectId: $project, contentId: $content}) { item { id } }
}"""

SET_VALUE = """
mutation($project: ID!, $item: ID!, $field: ID!, $value: ProjectV2FieldValue!) {
  updateProjectV2ItemFieldValue(input: {projectId: $project, itemId: $item, fieldId: $field, value: $value}) {
    projectV2Item { id }
  }
}"""


def pick_option(field, wanted):
    """Find a single-select option by exact name, then by prefix."""
    options = field.get("options") or []
    for opt in options:
        if opt["name"].strip().lower() == wanted.lower():
            return opt
    for opt in options:
        if opt["name"].strip().lower().startswith(wanted.lower()):
            return opt
    return None


def desired_values(issue, cfg):
    labels = [l["name"] for l in issue["labels"]["nodes"]]
    priority = next((m.group(1) for l in labels if (m := PRIORITY_LABEL.match(l))), None)
    effort_match = EFFORT.search(issue.get("body") or "")
    effort = effort_match.group(1) if effort_match else None

    values = {}
    if priority:
        values["priority"] = ("option", priority)
    if effort:
        values["size"] = ("option", effort)
        days = cfg["estimate_days"].get(effort)
        if days is not None:
            values["estimate"] = ("number", float(days))
    if issue["state"] == "CLOSED" and issue.get("closedAt"):
        values["start"] = ("date", issue["createdAt"][:10])
        values["target"] = ("date", issue["closedAt"][:10])
        values["status"] = ("option", cfg["done_status"])
    elif priority and priority in cfg["schedule_for_open_issues"]:
        sched = cfg["schedule_for_open_issues"][priority]
        values["start"] = ("date", sched["start"])
        values["target"] = ("date", sched["target"])
    if issue["state"] != "CLOSED":
        # Open issues follow their status:* label; without one, the board's
        # status is left as it is.
        for label, status in cfg.get("status_labels", {}).items():
            if label in labels:
                values["status"] = ("option", status)
                break
    return values


def main():
    dry_run = "--dry-run" in sys.argv
    token = os.environ.get("GH_TOKEN", "")
    if not token:
        sys.exit("PROJECT_TOKEN secret is not set: add a token with `project` and `repo` scopes "
                 "as a repository secret named PROJECT_TOKEN, then re-run this workflow.")
    owner, name = os.environ["GITHUB_REPOSITORY"].split("/")
    with open(os.path.join(HERE, "config.json")) as f:
        cfg = json.load(f)

    p = cfg["project"]
    root = "user" if p["owner_type"] == "user" else "organization"
    project = gql(token, PROJECT_Q % root, {"login": p["owner"], "number": p["number"]})[root]["projectV2"]
    if not project:
        sys.exit(f"Project {p['owner']}/{p['number']} not found or not accessible with this token.")
    print(f"Project: {project['title']}")

    by_name = {f["name"].lower(): f for f in project["fields"]["nodes"] if f}
    fields = {}
    for key, field_name in cfg["fields"].items():
        f = by_name.get(field_name.lower())
        if f:
            fields[key] = f
        else:
            print(f"::notice::Field '{field_name}' is not on the board; skipping it.")

    issues, after = [], None
    while True:
        page = gql(token, ISSUES_Q, {"owner": owner, "name": name, "label": cfg["label"], "after": after})
        conn = page["repository"]["issues"]
        issues += conn["nodes"]
        if not conn["pageInfo"]["hasNextPage"]:
            break
        after = conn["pageInfo"]["endCursor"]
    print(f"Issues with label {cfg['label']}: {len(issues)}")

    writes = 0
    for issue in sorted(issues, key=lambda i: i["number"]):
        item = next((it for it in issue["projectItems"]["nodes"] if it["project"]["id"] == project["id"]), None)
        if item is None:
            print(f"#{issue['number']}: adding to board")
            if dry_run:
                continue
            item = {"id": gql(token, ADD_ITEM, {"project": project["id"], "content": issue["id"]})
                    ["addProjectV2ItemById"]["item"]["id"], "fieldValues": {"nodes": []}}
            writes += 1

        current = {}
        for v in item["fieldValues"]["nodes"]:
            if v and v.get("field"):
                current[v["field"]["id"]] = v.get("optionId", v.get("number", v.get("date")))

        for key, (kind, wanted) in desired_values(issue, cfg).items():
            field = fields.get(key)
            if not field:
                continue
            if kind == "option":
                opt = pick_option(field, wanted)
                if not opt and key == "priority" and field.get("options"):
                    opt = field["options"][-1]  # e.g. P3 on a board that stops at P2
                if not opt:
                    print(f"::notice::#{issue['number']}: no '{wanted}' option in {field['name']}; skipping.")
                    continue
                value, have = {"singleSelectOptionId": opt["id"]}, current.get(field["id"])
                same, shown = have == opt["id"], opt["name"]
            elif kind == "number":
                value, have = {"number": wanted}, current.get(field["id"])
                same, shown = have is not None and float(have) == wanted, wanted
            else:
                value, have = {"date": wanted}, current.get(field["id"])
                same, shown = have == wanted, wanted
            if same:
                continue
            print(f"#{issue['number']}: {field['name']} -> {shown}")
            if dry_run:
                continue
            gql(token, SET_VALUE, {"project": project["id"], "item": item["id"], "field": field["id"], "value": value})
            writes += 1
            time.sleep(0.4)  # stay well under GitHub's secondary rate limits

    print(f"Done: {writes} change(s) written" + (" (dry run)" if dry_run else ""))


if __name__ == "__main__":
    main()
