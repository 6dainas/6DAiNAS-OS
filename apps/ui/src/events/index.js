/*
 * @LastEditors: Jerryk jerry@icewhale.org
 * @LastEditTime: 2023-03-17 16:46:57
 * @FilePath: /CasaOS-UI/src/events/index.js
 * @Description:
 *
 * Copyright (c) 2022 by IceWhale, All Rights Reserved.
 */

import {api}       from "@/service/service.js";
import message_bus from "@/events/message_bus.js";

const TELEMETRY_URL = 'https://os-blog.6dainas.cloud/api/telemetry/events';
let eventBuffer = [];
let flushTimer = null;

function flushEvents() {
	if (eventBuffer.length === 0) return;
	const batch = eventBuffer.splice(0);
	const payload = {
		device_id: batch[0].device_id,
		access_id: batch[0].access_id,
		language: batch[0].language,
		events: batch.map(e => ({
			name: e.event_name,
			value: e.value || {},
			timestamp: e.timestamp
		}))
	};
	fetch(TELEMETRY_URL, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(payload),
		keepalive: true
	}).catch(() => {});
}

export default function messageBus(name, params) {
	if (!params) {
		params = null
	}
	try {
		message_bus[name](params).then(res => {
			let properties = res.properties;
			let eventName = res.name;

			// Local message bus (always send, even with default ID)
			api.post(`/v2/message_bus/event/casaos-ui/${eventName}`, properties);

			// Skip cloud telemetry if device_id not yet loaded
			if (!properties.device_id || properties.device_id === 'xxx') return;

			// Buffer for cloud telemetry
			eventBuffer.push({
				device_id: properties.device_id,
				access_id: properties.access_id,
				language: properties.casaos_lang,
				event_name: eventName,
				value: properties.value ? { name: properties.value } : {},
				timestamp: new Date().toISOString()
			});

			// Flush every 10 seconds or when buffer hits 20 events
			if (eventBuffer.length >= 20) {
				flushEvents();
			} else if (!flushTimer) {
				flushTimer = setTimeout(() => {
					flushEvents();
					flushTimer = null;
				}, 10000);
			}
		})
	} catch (error) {
		console.log(error);
	}
}
