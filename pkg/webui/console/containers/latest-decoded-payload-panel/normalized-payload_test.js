// Copyright © 2026 The Things Network Foundation, The Things Industries B.V.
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
import ReactDOM from 'react-dom'
import { act } from 'react-dom/test-utils'
import { IntlProvider } from 'react-intl'

import NormalizedPayload from './normalized-payload'

jest.mock('@ttn-lw/lib/selectors/env', () => ({
  selectApplicationConfig: () => ({
    documentation_base_url: 'https://www.thethingsindustries.com/docs',
  }),
  selectApplicationRootPath: () => '/console',
  selectAssetsRootPath: () => '/assets',
  selectDocumentationUrlConfig: () => 'https://www.thethingsindustries.com/docs',
  selectSupportLinkConfig: () => '',
}))

describe('<NormalizedPayload />', () => {
  let container
  let consoleErrorSpy

  beforeEach(() => {
    container = document.createElement('div')
    document.body.appendChild(container)
    consoleErrorSpy = jest.spyOn(console, 'error')
  })

  afterEach(() => {
    act(() => {
      ReactDOM.unmountComponentAtNode(container)
    })
    container.remove()
    container = null
    consoleErrorSpy.mockRestore()
  })

  const renderComponent = payload => {
    act(() => {
      ReactDOM.render(
        <IntlProvider locale="en" messages={{}}>
          <NormalizedPayload payload={payload} />
        </IntlProvider>,
        container,
      )
    })
  }

  it('renders a single measurement with all domains without PropTypes or key warnings', () => {
    renderComponent({
      time: '2025-07-15T10:35:04Z',
      battery: 3.6,
      soil: { depth: 10, moisture: 40, temperature: 15, ec: 1.1, pH: 6.5, n: 10, p: 20, k: 30 },
      air: { location: 'indoor', temperature: 22.5, relativeHumidity: 50 },
      wind: { speed: 0, direction: 0 },
      rain: { intensity: 1.5, cumulative: 12 },
      water: { leak: false, temperature: 19.5 },
      metering: { water: { total: 42 } },
      action: { motion: { detected: false, count: 0 }, contactState: 'closed' },
      position: { latitude: 52.37, longitude: 4.89 },
    })

    const text = container.textContent

    expect(text).toContain('3.6V')
    expect(text).toContain('Phosphorus 20 ppm')
    expect(text).toContain('Indoor')
    expect(text).toContain('0 m/s')
    expect(text).toContain('North')
    expect(text).toContain('1.5 mm/h')
    expect(text).toContain('No leak detected')
    expect(text).toContain('42L water')
    expect(text).toContain('No motion detected')
    expect(text).toContain('Latitude: 52.37°')
    expect(text).toContain('vendor information')
    expect(text).not.toContain("vendor's informations")
    expect(consoleErrorSpy).not.toHaveBeenCalled()
  })

  it('renders multi-measurement payloads such as Dragino LHT65 without duplicate key warnings', () => {
    renderComponent([
      { air: { location: 'indoor', temperature: 22.5, relativeHumidity: 55.1 } },
      { air: { location: 'outdoor', temperature: 18.2 }, battery: 3.01 },
    ])

    const text = container.textContent

    expect(text).toContain('Indoor')
    expect(text).toContain('22.5°C')
    expect(text).toContain('55.1% relative humidity')
    expect(text).toContain('Outdoor')
    expect(text).toContain('18.2°C')
    expect(text).toContain('3.01V')
    expect(consoleErrorSpy).not.toHaveBeenCalled()
  })
})
