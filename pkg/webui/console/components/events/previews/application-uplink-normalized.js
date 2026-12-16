// Copyright © 2022 The Things Network Foundation, The Things Industries B.V.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

import React from 'react'
import { capitalize, isPlainObject } from 'lodash'

import PropTypes from '@ttn-lw/lib/prop-types'
import sharedMessages from '@ttn-lw/lib/shared-messages'

import messages from '../messages'

import DescriptionList from './shared/description-list'
import JSONPayload from './shared/json-payload'

const DOMAIN_TITLES = {
  soil: sharedMessages.normalizedPayloadSoil,
  air: sharedMessages.normalizedPayloadAir,
  wind: sharedMessages.normalizedPayloadWind,
  rain: sharedMessages.normalizedPayloadRain,
  water: sharedMessages.normalizedPayloadWater,
  metering: sharedMessages.normalizedPayloadMetering,
  action: sharedMessages.normalizedPayloadAction,
  position: sharedMessages.normalizedPayloadPosition,
}

const KNOWN_DOMAINS = Object.keys(DOMAIN_TITLES)

const hasFields = value =>
  isPlainObject(value) &&
  Object.values(value).some(v => (isPlainObject(v) ? hasFields(v) : v !== undefined && v !== null))

const ApplicationUplinkNormalizedPreview = React.memo(({ event }) => {
  const { data, identifiers } = event
  const deviceIds = identifiers?.[0]?.device_ids
  const normalizedPayload = isPlainObject(data?.normalized_payload) ? data.normalized_payload : {}
  const domains = [
    ...KNOWN_DOMAINS,
    ...Object.keys(normalizedPayload).filter(
      key => key !== 'time' && key !== 'battery' && !KNOWN_DOMAINS.includes(key),
    ),
  ]

  return (
    <DescriptionList>
      <DescriptionList.Byte title={messages.devAddr} data={deviceIds?.dev_addr} />
      {typeof normalizedPayload.time === 'string' && normalizedPayload.time && (
        <DescriptionList.Item title={sharedMessages.time} data={normalizedPayload.time} />
      )}
      {typeof normalizedPayload.battery === 'number' &&
        Number.isFinite(normalizedPayload.battery) && (
          <DescriptionList.Item
            title={sharedMessages.normalizedPayloadBattery}
            data={`${normalizedPayload.battery}V`}
          />
        )}
      {domains.map(
        domain =>
          hasFields(normalizedPayload[domain]) && (
            <DescriptionList.Item
              key={domain}
              title={KNOWN_DOMAINS.includes(domain) ? DOMAIN_TITLES[domain] : capitalize(domain)}
            >
              <JSONPayload data={normalizedPayload[domain]} />
            </DescriptionList.Item>
          ),
      )}
    </DescriptionList>
  )
})

ApplicationUplinkNormalizedPreview.propTypes = {
  event: PropTypes.event.isRequired,
}

export default ApplicationUplinkNormalizedPreview
