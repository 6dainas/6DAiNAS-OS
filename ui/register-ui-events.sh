#!/usr/bin/bash

# Register 6DAiNAS-OS UI event types with the message bus on boot.
# Called from /etc/6dainas/start.d/register-ui-events.sh by the installer.

runtime_file="/var/run/6dainas/message-bus.url"
ui_message_bus_file="/var/lib/6dainas/ui-message-bus.json"

if [ -f "$runtime_file" ] && [ -f "$ui_message_bus_file" ]; then
    MESSAGE_BUS_URL=$(cat "$runtime_file")
    curl -X POST "$MESSAGE_BUS_URL/v2/message_bus/event_type" \
        -H "Content-Type: application/json" \
        -d @"$ui_message_bus_file"
    echo "6DAiNAS-OS UI events registered"
else
    echo "Message bus URL or ui-message-bus.json not found (expected at $runtime_file and $ui_message_bus_file)"
fi
