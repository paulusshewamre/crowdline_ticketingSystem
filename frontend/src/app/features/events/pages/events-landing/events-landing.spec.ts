import { ComponentFixture, TestBed } from '@angular/core/testing';
import { EventsLanding } from './events-landing';

describe('EventsLanding', () => {
  let component: EventsLanding;
  let fixture: ComponentFixture<EventsLanding>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [EventsLanding],
    }).compileComponents();

    fixture = TestBed.createComponent(EventsLanding);
    component = fixture.componentInstance;
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });
});
